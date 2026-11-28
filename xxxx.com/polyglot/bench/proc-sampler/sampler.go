package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Sample là một lần đọc ps của một process.
// CPUSeconds là thời gian CPU cộng dồn (user+sys); %CPU tính từ delta giữa hai mẫu.
// At là wall-clock ngay sau khi `ps -o time=` trả về — Δwall của %CPU đo giữa hai At,
// không phải giữa hai lần tick (tick còn gồm lsof/ps của các cổng khác).
type Sample struct {
	PID        int
	At         time.Time
	CPUSeconds float64
	RSSBytes   int64
	Threads    int
}

// parseCPUTime đọc thời gian CPU dạng [[dd-]hh:]mm:ss.ss (macOS: phút không giới hạn,
// ví dụ "761:18.79"), hoặc chỉ giây "3.25". Trả về số giây.
func parseCPUTime(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("parseCPUTime: empty")
	}
	days := 0.0
	if d, rest, ok := strings.Cut(s, "-"); ok {
		n, err := strconv.ParseUint(d, 10, 32)
		if err != nil {
			return 0, fmt.Errorf("parseCPUTime days %q: %w", s, err)
		}
		days, s = float64(n), rest
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0, fmt.Errorf("parseCPUTime %q: too many fields", s)
	}
	secs, err := strconv.ParseFloat(parts[len(parts)-1], 64)
	if err != nil || secs < 0 {
		return 0, fmt.Errorf("parseCPUTime seconds %q: %v", s, err)
	}
	mult := 60.0
	for i := len(parts) - 2; i >= 0; i-- {
		n, err := strconv.ParseUint(parts[i], 10, 32)
		if err != nil {
			return 0, fmt.Errorf("parseCPUTime %q: %w", s, err)
		}
		secs += float64(n) * mult
		mult *= 60
	}
	return days*86400 + secs, nil
}

// cpuPercent = Δcpu_seconds / Δwall_seconds × 100 (800 = 8 nhân bận hoàn toàn).
func cpuPercent(prevCPU, curCPU float64, prevWall, curWall time.Time) float64 {
	wall := curWall.Sub(prevWall).Seconds()
	if wall <= 0 {
		return 0
	}
	d := curCPU - prevCPU
	if d < 0 {
		d = 0
	}
	return d / wall * 100
}

// parsePs đọc chuỗi "<cputime> <rss KiB> <threads>" (khoảng trắng tuỳ ý).
// cpuSeconds là thời gian CPU cộng dồn tính bằng giây (xem parseCPUTime).
func parsePs(out string) (cpuSeconds float64, rssBytes int64, threads int, err error) {
	f := strings.Fields(out)
	if len(f) != 3 {
		return 0, 0, 0, fmt.Errorf("parsePs: want 3 fields, got %d in %q", len(f), out)
	}
	if cpuSeconds, err = parseCPUTime(f[0]); err != nil {
		return 0, 0, 0, fmt.Errorf("parsePs cpu: %w", err)
	}
	rssKiB, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("parsePs rss: %w", err)
	}
	if threads, err = strconv.Atoi(f[2]); err != nil {
		return 0, 0, 0, fmt.Errorf("parsePs threads: %w", err)
	}
	return cpuSeconds, rssKiB * 1024, threads, nil
}

const (
	// execTimeout giới hạn mỗi lần gọi lsof/ps: một lệnh treo không được làm tick đứng mãi.
	execTimeout = 2 * time.Second
	// maxSampleAge: /sample trả 503 khi mẫu mới nhất cũ hơn ngưỡng này (tick bị kẹt/chậm).
	maxSampleAge = 3 * time.Second
)

// runCmd chạy lệnh với timeout execTimeout (process bị kill khi hết hạn).
func runCmd(name string, args ...string) ([]byte, error) {
	return runCmdTimeout(execTimeout, name, args...)
}

func runCmdTimeout(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 500 * time.Millisecond // không chờ mãi pipe do process con giữ
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%s timed out after %v: %w", name, timeout, ctx.Err())
	}
	return out, err
}

// findListenPid trả PID đang LISTEN trên cổng TCP (lsof -nP -iTCP:<port> -sTCP:LISTEN -t).
func findListenPid(port int) (int, error) {
	out, err := runCmd("lsof", "-nP", fmt.Sprintf("-iTCP:%d", port), "-sTCP:LISTEN", "-t")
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

// sampleOnce: ps -o time=,rss= -p <pid>; số thread = số dòng của `ps -M -p <pid>` trừ header.
func sampleOnce(pid int) (Sample, error) {
	p := strconv.Itoa(pid)
	cr, err := runCmd("ps", "-o", "time=,rss=", "-p", p)
	at := time.Now()
	if err != nil {
		return Sample{}, fmt.Errorf("ps time/rss pid %d: %w", pid, err)
	}
	m, err := runCmd("ps", "-M", "-p", p)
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
	return Sample{PID: pid, At: at, CPUSeconds: cpu, RSSBytes: rss, Threads: th}, nil
}

// langState: trạng thái hiện tại của một lang đang có process.
type langState struct {
	last      Sample // last.At là mốc wall của mẫu CPU
	cpu       float64
	cpuOK     bool      // false cho tới khi có hai mẫu liên tiếp cùng PID
	sampledAt time.Time // lúc mẫu này được lấy; /sample trả 503 khi cũ hơn maxSampleAge
}

type sampler struct {
	ports   map[int]string
	order   []int // các cổng theo thứ tự tăng dần: tick lấy mẫu theo thứ tự cố định
	reg     *prometheus.Registry
	cpu     *prometheus.GaugeVec
	rss     *prometheus.GaugeVec
	threads *prometheus.GaugeVec

	now func() time.Time // đồng hồ cho kiểm tra độ cũ của mẫu (test thay được)

	mu    sync.RWMutex
	state map[string]langState // vắng mặt = không có process
}

func newSampler(ports map[int]string) *sampler {
	s := &sampler{
		ports: ports,
		reg:   prometheus.NewRegistry(),
		cpu: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bench_process_cpu_percent",
			Help: "Process CPU percent from delta of cumulative CPU time between samples (100 = one full core).",
		}, []string{"lang"}),
		rss: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bench_process_rss_bytes", Help: "Process resident set size in bytes.",
		}, []string{"lang"}),
		threads: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bench_process_threads", Help: "Process thread count.",
		}, []string{"lang"}),
		now:   time.Now,
		state: map[string]langState{},
	}
	for port := range ports {
		s.order = append(s.order, port)
	}
	slices.Sort(s.order)
	s.reg.MustRegister(s.cpu, s.rss, s.threads)
	return s
}

// tick lấy mẫu mọi cổng một lần (thứ tự cổng cố định) rồi apply.
func (s *sampler) tick() {
	obs := make(map[string]Sample, len(s.ports))
	for _, port := range s.order {
		lang := s.ports[port]
		pid, err := findListenPid(port)
		if err != nil {
			continue
		}
		smp, err := sampleOnce(pid)
		if err != nil {
			continue
		}
		obs[lang] = smp
	}
	s.apply(time.Now(), obs)
}

// apply cập nhật gauge từ các mẫu của một tick (tickTime = lúc tick kết thúc).
// Δwall của %CPU lấy từ Sample.At; tickTime chỉ dùng thay khi mẫu không có At.
// CPU chỉ được publish khi mẫu trước cùng PID tồn tại; lang vắng mặt bị xoá label.
func (s *sampler) apply(tickTime time.Time, obs map[string]Sample) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make(map[string]langState, len(obs))
	for _, lang := range s.ports {
		smp, ok := obs[lang]
		if !ok {
			s.cpu.DeleteLabelValues(lang)
			s.rss.DeleteLabelValues(lang)
			s.threads.DeleteLabelValues(lang)
			continue
		}
		if smp.At.IsZero() {
			smp.At = tickTime
		}
		st := langState{last: smp, sampledAt: smp.At}
		if prev, had := s.state[lang]; had && prev.last.PID == smp.PID && smp.At.After(prev.last.At) {
			st.cpu = cpuPercent(prev.last.CPUSeconds, smp.CPUSeconds, prev.last.At, smp.At)
			st.cpuOK = true
			s.cpu.WithLabelValues(lang).Set(st.cpu)
		} else {
			s.cpu.DeleteLabelValues(lang)
		}
		s.rss.WithLabelValues(lang).Set(float64(smp.RSSBytes))
		s.threads.WithLabelValues(lang).Set(float64(smp.Threads))
		next[lang] = st
	}
	s.state = next
}

func (s *sampler) handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(s.reg, promhttp.HandlerOpts{}))
	mux.HandleFunc("/sample", func(w http.ResponseWriter, r *http.Request) {
		lang := r.URL.Query().Get("lang")
		s.mu.RLock()
		st, ok := s.state[lang]
		s.mu.RUnlock()
		if !ok {
			http.Error(w, fmt.Sprintf("no process for lang %q", lang), http.StatusNotFound)
			return
		}
		if !st.cpuOK {
			http.Error(w, fmt.Sprintf("cpu for lang %q not ready (need two samples)", lang), http.StatusServiceUnavailable)
			return
		}
		if age := s.now().Sub(st.sampledAt); age > maxSampleAge {
			http.Error(w, fmt.Sprintf("sample for lang %q is stale (%v old > %v)", lang, age.Round(time.Millisecond), maxSampleAge),
				http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			CPU float64 `json:"cpu"`
			RSS int64   `json:"rss"`
		}{st.cpu, st.last.RSSBytes})
	})
	return mux
}
