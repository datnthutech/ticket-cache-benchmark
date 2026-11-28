package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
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
	if s.RSSBytes <= 0 || s.Threads <= 0 || s.CPU < 0 {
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
