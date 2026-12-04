package main

import (
	"encoding/json"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestParsePs(t *testing.T) {
	cpu, rss, threads, err := parsePs("  152.3  48212  37\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cpu != 152.3 {
		t.Errorf("cpu = %v, want 152.3", cpu)
	}
	if rss != 48212*1024 {
		t.Errorf("rss = %v, want %v", rss, 48212*1024)
	}
	if threads != 37 {
		t.Errorf("threads = %v, want 37", threads)
	}
}

func TestParsePsCPUTimeField(t *testing.T) {
	cpu, rss, threads, err := parsePs(" 1:02:03.04  100  5")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(cpu-3723.04) > 1e-9 || rss != 102400 || threads != 5 {
		t.Errorf("got cpu=%v rss=%v threads=%v", cpu, rss, threads)
	}
}

func TestParseCPUTime(t *testing.T) {
	cases := map[string]float64{
		"0:01.50":    1.5,
		"12:34.56":   754.56,
		"1:02:03.04": 3723.04,
		"761:18.79":  45678.79, // macOS: phút không giới hạn
		"2-01:00:00": 2*86400 + 3600,
		"3.25":       3.25,
		" 0:01.50\n": 1.5,
	}
	for in, want := range cases {
		got, err := parseCPUTime(in)
		if err != nil {
			t.Errorf("parseCPUTime(%q) error: %v", in, err)
			continue
		}
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("parseCPUTime(%q) = %v, want %v", in, got, want)
		}
	}
	for _, bad := range []string{"", "abc", "1:xx.00", "1:2:3:4", "x-01:00:00"} {
		if _, err := parseCPUTime(bad); err == nil {
			t.Errorf("parseCPUTime(%q) expected error", bad)
		}
	}
}

func TestCPUPercent(t *testing.T) {
	t0 := time.Unix(1000, 0)
	if got := cpuPercent(10.0, 11.5, t0, t0.Add(time.Second)); math.Abs(got-150.0) > 1e-9 {
		t.Errorf("1.5s CPU / 1s wall = %v, want 150", got)
	}
	if got := cpuPercent(0, 16, t0, t0.Add(2*time.Second)); math.Abs(got-800.0) > 1e-9 {
		t.Errorf("16s CPU / 2s wall = %v, want 800", got)
	}
	if got := cpuPercent(5, 5, t0, t0.Add(time.Second)); got != 0 {
		t.Errorf("idle = %v, want 0", got)
	}
}

func TestParsePsRejectsGarbage(t *testing.T) {
	if _, _, _, err := parsePs(""); err == nil {
		t.Error("expected error for empty output")
	}
	if _, _, _, err := parsePs("abc 1 2"); err == nil {
		t.Error("expected error for non-numeric cpu")
	}
}

func listen(t *testing.T) (net.Listener, int) {
	t.Helper()
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln, ln.Addr().(*net.TCPAddr).Port
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

func TestFindListenPid(t *testing.T) {
	_, port := listen(t)
	pid, err := findListenPid(port)
	if err != nil {
		t.Fatalf("findListenPid: %v", err)
	}
	if pid != os.Getpid() {
		t.Errorf("pid = %d, want %d", pid, os.Getpid())
	}
}

func TestFindListenPidNoProcess(t *testing.T) {
	if _, err := findListenPid(freePort(t)); err == nil {
		t.Error("expected error for port with no listener")
	}
}

func TestSampleOnceSelf(t *testing.T) {
	s, err := sampleOnce(os.Getpid())
	if err != nil {
		t.Fatalf("sampleOnce: %v", err)
	}
	if s.RSSBytes <= 0 || s.Threads <= 0 || s.CPUSeconds < 0 {
		t.Errorf("implausible sample: %+v", s)
	}
}

func get(t *testing.T, h http.Handler, path string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(body)
}

func TestMetricsOmitsDeadPort(t *testing.T) {
	_, livePort := listen(t)
	s := newSampler(map[int]string{livePort: "java", freePort(t): "rust"})
	s.tick() // lần đầu: chưa có CPU
	s.tick()

	code, body := get(t, s.handler(), "/metrics")
	if code != 200 {
		t.Fatalf("status = %d", code)
	}
	if strings.Contains(body, `lang="rust"`) {
		t.Errorf("metrics should not contain lang=\"rust\":\n%s", body)
	}
	for _, name := range []string{"bench_process_cpu_percent", "bench_process_rss_bytes", "bench_process_threads"} {
		if !strings.Contains(body, name+`{lang="java"}`) {
			t.Errorf("missing %s{lang=\"java\"} in:\n%s", name, body)
		}
	}
}

func TestMetricsDropsLabelWhenProcessGone(t *testing.T) {
	ln, port := listen(t)
	s := newSampler(map[int]string{port: "go"})
	s.tick()
	if _, body := get(t, s.handler(), "/metrics"); !strings.Contains(body, `lang="go"`) {
		t.Fatalf("expected lang=\"go\" while listening:\n%s", body)
	}
	ln.Close()
	s.tick()
	if _, body := get(t, s.handler(), "/metrics"); strings.Contains(body, `lang="go"`) {
		t.Errorf("lang=\"go\" should be removed after process gone:\n%s", body)
	}
	if code, _ := get(t, s.handler(), "/sample?lang=go"); code != 404 {
		t.Errorf("/sample after gone: status = %d, want 404", code)
	}
}

func TestSampleEndpoint(t *testing.T) {
	_, port := listen(t)
	s := newSampler(map[int]string{port: "java", freePort(t): "rust"})
	s.tick()
	s.tick()
	h := s.handler()

	code, body := get(t, h, "/sample?lang=java")
	if code != 200 {
		t.Fatalf("status = %d, body=%s", code, body)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("invalid json %q: %v", body, err)
	}
	if len(got) != 2 || got["cpu"] == nil || got["rss"] == nil {
		t.Fatalf("want exactly keys cpu,rss; got %s", body)
	}
	var rss int64
	if err := json.Unmarshal(got["rss"], &rss); err != nil || rss <= 0 {
		t.Errorf("rss must be positive int, got %s (%v)", got["rss"], err)
	}
	var cpu float64
	if err := json.Unmarshal(got["cpu"], &cpu); err != nil || cpu < 0 {
		t.Errorf("cpu must be non-negative float, got %s (%v)", got["cpu"], err)
	}

	if code, _ := get(t, h, "/sample?lang=rust"); code != 404 {
		t.Errorf("no process: status = %d, want 404", code)
	}
	if code, _ := get(t, h, "/sample?lang=cobol"); code != 404 {
		t.Errorf("unknown lang: status = %d, want 404", code)
	}
}

func TestApplyCPUFromDelta(t *testing.T) {
	s := newSampler(map[int]string{1: "go"})
	h := s.handler()
	t0 := time.Unix(1000, 0)
	at := func(sec float64) time.Time { return t0.Add(time.Duration(sec * float64(time.Second))) }
	s.now = func() time.Time { return at(1.5) } // mẫu at(1) còn mới khi gọi /sample

	// Mẫu đầu tiên của PID: RSS/threads có, CPU chưa có.
	s.apply(at(0), map[string]Sample{"go": {PID: 42, At: at(0), CPUSeconds: 10, RSSBytes: 2048, Threads: 4}})
	_, body := get(t, h, "/metrics")
	if strings.Contains(body, `bench_process_cpu_percent{lang="go"}`) {
		t.Errorf("first sample must not publish CPU:\n%s", body)
	}
	if !strings.Contains(body, `bench_process_rss_bytes{lang="go"} 2048`) || !strings.Contains(body, `bench_process_threads{lang="go"} 4`) {
		t.Errorf("first sample must publish rss/threads:\n%s", body)
	}
	if code, _ := get(t, h, "/sample?lang=go"); code != http.StatusServiceUnavailable {
		t.Errorf("/sample before CPU ready: status = %d, want 503", code)
	}

	// Mẫu thứ hai cùng PID: 1.5s CPU / 1s wall = 150%.
	s.apply(at(1), map[string]Sample{"go": {PID: 42, At: at(1), CPUSeconds: 11.5, RSSBytes: 4096, Threads: 4}})
	_, body = get(t, h, "/metrics")
	if !strings.Contains(body, `bench_process_cpu_percent{lang="go"} 150`) {
		t.Errorf("want cpu 150:\n%s", body)
	}
	code, js := get(t, h, "/sample?lang=go")
	if code != 200 || strings.TrimSpace(js) != `{"cpu":150,"rss":4096}` {
		t.Errorf("/sample = %d %s", code, js)
	}

	// PID đổi: CPU bị bỏ, chờ mẫu kế tiếp.
	s.apply(at(2), map[string]Sample{"go": {PID: 77, At: at(2), CPUSeconds: 0.2, RSSBytes: 1024, Threads: 2}})
	_, body = get(t, h, "/metrics")
	if strings.Contains(body, `bench_process_cpu_percent{lang="go"}`) {
		t.Errorf("PID change must drop CPU:\n%s", body)
	}
	s.apply(at(4), map[string]Sample{"go": {PID: 77, At: at(4), CPUSeconds: 1.2, RSSBytes: 1024, Threads: 2}})
	_, body = get(t, h, "/metrics")
	if !strings.Contains(body, `bench_process_cpu_percent{lang="go"} 50`) {
		t.Errorf("want cpu 50 after PID change:\n%s", body)
	}

	// Thời điểm tick khác thời điểm ps chạy: CPU phải dùng Sample.At.
	// Tick cách nhau đúng 1s (5 -> 6) nhưng ps đọc ở 4.9 và 6.15 (Δ=1.25s):
	// 1.0s CPU / 1.25s = 80% (dùng thời gian tick sẽ ra 100%).
	s.apply(at(5), map[string]Sample{"go": {PID: 77, At: at(4.9), CPUSeconds: 2.0, RSSBytes: 1024, Threads: 2}})
	s.apply(at(6), map[string]Sample{"go": {PID: 77, At: at(6.15), CPUSeconds: 3.0, RSSBytes: 1024, Threads: 2}})
	_, body = get(t, h, "/metrics")
	if !strings.Contains(body, `bench_process_cpu_percent{lang="go"} 80`+"\n") {
		t.Errorf("want cpu 80 from Sample.At delta:\n%s", body)
	}

	// Process biến mất rồi quay lại cùng PID: vẫn phải coi là mẫu đầu.
	s.apply(at(7), map[string]Sample{})
	s.apply(at(8), map[string]Sample{"go": {PID: 77, At: at(8), CPUSeconds: 9, RSSBytes: 1024, Threads: 2}})
	_, body = get(t, h, "/metrics")
	if strings.Contains(body, `bench_process_cpu_percent{lang="go"}`) {
		t.Errorf("reappearing process must not publish CPU on first sample:\n%s", body)
	}
}

func TestSampleStaleReturns503(t *testing.T) {
	s := newSampler(map[int]string{1: "go"})
	h := s.handler()
	t0 := time.Unix(1000, 0)
	var clock time.Time
	s.now = func() time.Time { return clock }

	s.apply(t0, map[string]Sample{"go": {PID: 42, At: t0, CPUSeconds: 10, RSSBytes: 2048, Threads: 4}})
	s.apply(t0.Add(time.Second), map[string]Sample{"go": {PID: 42, At: t0.Add(time.Second), CPUSeconds: 11, RSSBytes: 2048, Threads: 4}})

	clock = t0.Add(time.Second + maxSampleAge) // đúng ngưỡng: vẫn phục vụ
	if code, body := get(t, h, "/sample?lang=go"); code != 200 {
		t.Fatalf("fresh sample: status = %d (%s), want 200", code, body)
	}
	clock = t0.Add(time.Second + maxSampleAge + time.Millisecond) // tick kẹt: mẫu quá cũ
	code, body := get(t, h, "/sample?lang=go")
	if code != http.StatusServiceUnavailable || !strings.Contains(body, "stale") {
		t.Errorf("stale sample: status = %d body=%q, want 503 stale", code, body)
	}
	// Tick mới tới -> lại phục vụ.
	s.apply(clock, map[string]Sample{"go": {PID: 42, At: clock, CPUSeconds: 12, RSSBytes: 2048, Threads: 4}})
	if code, _ := get(t, h, "/sample?lang=go"); code != 200 {
		t.Errorf("after new tick: status = %d, want 200", code)
	}
}

func TestStateRecordsSampleTime(t *testing.T) {
	_, port := listen(t)
	s := newSampler(map[int]string{port: "java"})
	before := time.Now()
	s.tick()
	s.mu.RLock()
	st := s.state["java"]
	s.mu.RUnlock()
	if st.sampledAt.Before(before) || st.sampledAt.After(time.Now()) {
		t.Errorf("sampledAt = %v, want within tick", st.sampledAt)
	}
}

func TestRunCmdTimeout(t *testing.T) {
	start := time.Now()
	_, err := runCmdTimeout(100*time.Millisecond, "sleep", "5")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want timeout", err)
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Errorf("runCmdTimeout took %v, want ~100ms", d)
	}
	if out, err := runCmdTimeout(execTimeout, "echo", "ok"); err != nil || strings.TrimSpace(string(out)) != "ok" {
		t.Errorf("echo: out=%q err=%v", out, err)
	}
}

func TestSampleOnceSetsAt(t *testing.T) {
	before := time.Now()
	smp, err := sampleOnce(os.Getpid())
	after := time.Now()
	if err != nil {
		t.Fatalf("sampleOnce: %v", err)
	}
	if smp.At.Before(before) || smp.At.After(after) {
		t.Errorf("At = %v, want within [%v, %v]", smp.At, before, after)
	}
}

func TestPortsIteratedInSortedOrder(t *testing.T) {
	s := newSampler(map[int]string{1125: "dotnet", 1122: "java", 1124: "rust", 1123: "go"})
	want := []int{1122, 1123, 1124, 1125}
	if len(s.order) != len(want) {
		t.Fatalf("order = %v, want %v", s.order, want)
	}
	for i := range want {
		if s.order[i] != want[i] {
			t.Fatalf("order = %v, want %v", s.order, want)
		}
	}
}
