package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Sample là trạng thái tài nguyên hiện tại của một process.
type Sample struct {
	CPU      float64 // %CPU theo ps (có thể > 100 trên máy nhiều nhân)
	RSSBytes int64
	Threads  int
}

// parsePs đọc chuỗi "<%cpu> <rss KiB> <threads>" (khoảng trắng tuỳ ý).
func parsePs(out string) (cpu float64, rssBytes int64, threads int, err error) {
	f := strings.Fields(out)
	if len(f) != 3 {
		return 0, 0, 0, fmt.Errorf("parsePs: want 3 fields, got %d in %q", len(f), out)
	}
	if cpu, err = strconv.ParseFloat(f[0], 64); err != nil {
		return 0, 0, 0, fmt.Errorf("parsePs cpu: %w", err)
	}
	rssKiB, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("parsePs rss: %w", err)
	}
	if threads, err = strconv.Atoi(f[2]); err != nil {
		return 0, 0, 0, fmt.Errorf("parsePs threads: %w", err)
	}
	return cpu, rssKiB * 1024, threads, nil
}

// findListenPid trả PID đang LISTEN trên cổng TCP (lsof -nP -iTCP:<port> -sTCP:LISTEN -t).
func findListenPid(port int) (int, error) {
	out, err := exec.Command("lsof", "-nP", fmt.Sprintf("-iTCP:%d", port), "-sTCP:LISTEN", "-t").Output()
	if err != nil {
		// lsof thoát 1 khi không có kết quả
		return 0, fmt.Errorf("no listener on port %d: %w", port, err)
	}
	f := strings.Fields(string(out))
	if len(f) == 0 {
		return 0, fmt.Errorf("no listener on port %d", port)
	}
	return strconv.Atoi(f[0])
}

// sampleOnce: ps -o %cpu=,rss= -p <pid>; số thread = số dòng của `ps -M -p <pid>` trừ header.
func sampleOnce(pid int) (Sample, error) {
	p := strconv.Itoa(pid)
	cr, err := exec.Command("ps", "-o", "%cpu=,rss=", "-p", p).Output()
	if err != nil {
		return Sample{}, fmt.Errorf("ps cpu/rss pid %d: %w", pid, err)
	}
	m, err := exec.Command("ps", "-M", "-p", p).Output()
	if err != nil {
		return Sample{}, fmt.Errorf("ps -M pid %d: %w", pid, err)
	}
	threads := 0
	for i, line := range strings.Split(string(m), "\n") {
		if i > 0 && strings.TrimSpace(line) != "" {
			threads++
		}
	}
	cpu, rss, th, err := parsePs(fmt.Sprintf("%s %d", strings.TrimSpace(string(cr)), threads))
	if err != nil {
		return Sample{}, err
	}
	return Sample{CPU: cpu, RSSBytes: rss, Threads: th}, nil
}

type sampler struct {
	ports   map[int]string
	reg     *prometheus.Registry
	cpu     *prometheus.GaugeVec
	rss     *prometheus.GaugeVec
	threads *prometheus.GaugeVec

	mu      sync.RWMutex
	current map[string]Sample // lang -> sample mới nhất; vắng mặt = không có process
}

func newSampler(ports map[int]string) *sampler {
	s := &sampler{
		ports: ports,
		reg:   prometheus.NewRegistry(),
		cpu: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bench_process_cpu_percent", Help: "Process CPU percent (ps %cpu) of the app listening on the lang's port.",
		}, []string{"lang"}),
		rss: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bench_process_rss_bytes", Help: "Process resident set size in bytes.",
		}, []string{"lang"}),
		threads: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bench_process_threads", Help: "Process thread count.",
		}, []string{"lang"}),
		current: map[string]Sample{},
	}
	s.reg.MustRegister(s.cpu, s.rss, s.threads)
	return s
}

// tick lấy mẫu mọi cổng một lần; xoá label của lang không còn process.
func (s *sampler) tick() {
	next := make(map[string]Sample, len(s.ports))
	for port, lang := range s.ports {
		pid, err := findListenPid(port)
		if err != nil {
			continue
		}
		smp, err := sampleOnce(pid)
		if err != nil {
			continue
		}
		next[lang] = smp
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, lang := range s.ports {
		smp, ok := next[lang]
		if !ok {
			s.cpu.DeleteLabelValues(lang)
			s.rss.DeleteLabelValues(lang)
			s.threads.DeleteLabelValues(lang)
			continue
		}
		s.cpu.WithLabelValues(lang).Set(smp.CPU)
		s.rss.WithLabelValues(lang).Set(float64(smp.RSSBytes))
		s.threads.WithLabelValues(lang).Set(float64(smp.Threads))
	}
	s.current = next
}

func (s *sampler) handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(s.reg, promhttp.HandlerOpts{}))
	mux.HandleFunc("/sample", func(w http.ResponseWriter, r *http.Request) {
		lang := r.URL.Query().Get("lang")
		s.mu.RLock()
		smp, ok := s.current[lang]
		s.mu.RUnlock()
		if !ok {
			http.Error(w, fmt.Sprintf("no process for lang %q", lang), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			CPU float64 `json:"cpu"`
			RSS int64   `json:"rss"`
		}{smp.CPU, smp.RSSBytes})
	})
	return mux
}
