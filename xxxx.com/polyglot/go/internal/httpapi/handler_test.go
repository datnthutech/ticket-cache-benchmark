package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"ticketbench/internal/ticket"
)

type fakeService struct {
	data map[[2]int64]*ticket.TicketDetail
	err  error
}

func (f *fakeService) GetDetail(_ context.Context, t, d int64) (*ticket.TicketDetail, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.data[[2]int64{t, d}], nil
}

func detail1() *ticket.TicketDetail {
	desc := "SE1 - toa 5, ghế mềm"
	return &ticket.TicketDetail{
		ID: 1, Name: "Ghế ngồi mềm điều hoà", Description: &desc,
		StockInitial: 1000, StockAvailable: 1000, IsStockPrepared: true,
		PriceOriginal: 1200000, PriceFlash: 900000,
		SaleStartTime: time.Date(2026, 11, 27, 6, 17, 6, 0, time.Local),
		SaleEndTime:   time.Date(2026, 12, 28, 6, 17, 6, 0, time.Local),
		Status:        1, ActivityID: 1,
	}
}

type testServer struct {
	h   http.Handler
	reg *prometheus.Registry
}

func newTestServer(svc DetailService) *testServer {
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)
	return &testServer{h: NewRouter(svc, m, reg), reg: reg}
}

func (s *testServer) get(t *testing.T, path string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(body)
}

type result struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data"`
	Timestamp string          `json:"timestamp"`
}

func decode(t *testing.T, body string) result {
	t.Helper()
	var r result
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatalf("body not JSON: %v (%s)", err, body)
	}
	return r
}

func TestBadRequestTicketID(t *testing.T) {
	s := newTestServer(&fakeService{})
	code, body := s.get(t, "/ticket/abc/detail-v2/1")
	if code != 400 {
		t.Fatalf("status = %d", code)
	}
	r := decode(t, body)
	if r.Code != 400 || r.Message != "Invalid value for 'ticketId': abc" || string(r.Data) != "null" {
		t.Errorf("body = %s", body)
	}
}

func TestBadRequestDetailID(t *testing.T) {
	s := newTestServer(&fakeService{})
	code, body := s.get(t, "/ticket/1/detail-v2/x1")
	if code != 400 || decode(t, body).Message != "Invalid value for 'detailId': x1" {
		t.Errorf("status = %d body = %s", code, body)
	}
}

func TestNotFound(t *testing.T) {
	s := newTestServer(&fakeService{})
	code, body := s.get(t, "/ticket/1/detail-v2/999999")
	if code != 404 {
		t.Fatalf("status = %d", code)
	}
	r := decode(t, body)
	if r.Code != 404 || r.Message != "Ticket detail not found: ticketId=1, detailId=999999" || string(r.Data) != "null" {
		t.Errorf("body = %s", body)
	}
	if strings.Contains(body, "\n") {
		t.Error("body contains newline")
	}
}

func TestOKCompactBody(t *testing.T) {
	s := newTestServer(&fakeService{data: map[[2]int64]*ticket.TicketDetail{{1, 1}: detail1()}})
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ticket/1/detail-v2/1", nil))
	body := rec.Body.String()
	if rec.Code != 200 {
		t.Fatalf("status = %d body = %s", rec.Code, body)
	}
	if strings.Contains(body, "\n") {
		t.Errorf("body contains newline: %q", body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content-type = %q", ct)
	}
	if !strings.HasPrefix(body, `{"code":200,"message":"success","data":{"id":1,"ticketId":1,`) {
		t.Errorf("body = %s", body)
	}
	r := decode(t, body)
	if _, err := time.ParseInLocation("2006-01-02T15:04:05.999999999", r.Timestamp, time.Local); err != nil {
		t.Errorf("timestamp %q: %v", r.Timestamp, err)
	}
	if strings.ContainsAny(r.Timestamp, "Z+") {
		t.Errorf("timestamp has offset: %q", r.Timestamp)
	}
}

func TestServiceErrorIs500(t *testing.T) {
	s := newTestServer(&fakeService{err: errors.New("boom")})
	code, body := s.get(t, "/ticket/1/detail-v2/1")
	if code != 500 || decode(t, body).Code != 500 {
		t.Errorf("status = %d body = %s", code, body)
	}
}

func TestOtherMethodsNotRouted(t *testing.T) {
	s := newTestServer(&fakeService{})
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/ticket/1/detail-v2/1", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d", rec.Code)
	}
}

// ---------- metrics ----------

func findFamily(t *testing.T, reg *prometheus.Registry, name string) *dto.MetricFamily {
	t.Helper()
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		if mf.GetName() == name {
			return mf
		}
	}
	t.Fatalf("metric %s not found", name)
	return nil
}

func labels(m *dto.Metric) map[string]string {
	out := map[string]string{}
	for _, l := range m.GetLabel() {
		out[l.GetName()] = l.GetValue()
	}
	return out
}

func TestRequestHistogramLabels(t *testing.T) {
	s := newTestServer(&fakeService{data: map[[2]int64]*ticket.TicketDetail{{1, 1}: detail1()}})
	s.get(t, "/ticket/1/detail-v2/1")
	s.get(t, "/ticket/1/detail-v2/1")
	s.get(t, "/ticket/1/detail-v2/999999")
	s.get(t, "/ticket/abc/detail-v2/1")

	mf := findFamily(t, s.reg, "http_server_requests_seconds")
	if mf.GetType() != dto.MetricType_HISTOGRAM {
		t.Fatalf("type = %v", mf.GetType())
	}
	counts := map[string]uint64{}
	for _, m := range mf.GetMetric() {
		l := labels(m)
		if l["method"] != "GET" || l["uri"] != "/ticket/{ticketId}/detail-v2/{detailId}" || l["lang"] != "go" {
			t.Errorf("labels = %v", l)
		}
		counts[l["status"]] = m.GetHistogram().GetSampleCount()
	}
	want := map[string]uint64{"200": 2, "404": 1, "400": 1}
	for k, v := range want {
		if counts[k] != v {
			t.Errorf("status %s count = %d, want %d (all %v)", k, counts[k], v, counts)
		}
	}
}

func TestHistogramBucketsMatchContract(t *testing.T) {
	f, err := os.Open("../../../contract/latency-buckets.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var want []float64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		v, err := strconv.ParseFloat(line, 64)
		if err != nil {
			t.Fatalf("bad bucket line %q: %v", line, err)
		}
		want = append(want, v)
	}
	if len(want) != 67 {
		t.Fatalf("contract has %d buckets, expected 67", len(want))
	}
	if len(LatencyBuckets) != len(want) {
		t.Fatalf("LatencyBuckets has %d values, contract %d", len(LatencyBuckets), len(want))
	}
	for i := range want {
		if LatencyBuckets[i] != want[i] {
			t.Errorf("bucket[%d] = %v, contract %v", i, LatencyBuckets[i], want[i])
		}
	}

	// and the exported histogram really uses them
	s := newTestServer(&fakeService{})
	s.get(t, "/ticket/1/detail-v2/1")
	mf := findFamily(t, s.reg, "http_server_requests_seconds")
	b := mf.GetMetric()[0].GetHistogram().GetBucket()
	if len(b) != len(want) {
		t.Fatalf("exported buckets = %d, want %d", len(b), len(want))
	}
	for i := range b {
		if b[i].GetUpperBound() != want[i] {
			t.Errorf("exported bucket[%d] = %v, want %v", i, b[i].GetUpperBound(), want[i])
		}
	}
}

func TestCacheCounter(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)
	m.Inc("local")
	m.Inc("local")
	m.Inc("db")
	mf := findFamily(t, reg, "ticket_detail_cache_total")
	got := map[string]float64{}
	for _, mm := range mf.GetMetric() {
		l := labels(mm)
		if l["lang"] != "go" {
			t.Errorf("lang = %q", l["lang"])
		}
		got[l["source"]] = mm.GetCounter().GetValue()
	}
	if got["local"] != 2 || got["db"] != 1 {
		t.Errorf("counters = %v", got)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	s := newTestServer(&fakeService{})
	s.get(t, "/ticket/1/detail-v2/999999")
	code, body := s.get(t, "/metrics")
	if code != 200 {
		t.Fatalf("status = %d", code)
	}
	for _, want := range []string{
		`http_server_requests_seconds_bucket{lang="go",method="GET",status="404",uri="/ticket/{ticketId}/detail-v2/{detailId}",le="0.0001"}`,
		`http_server_requests_seconds_count{lang="go",method="GET",status="404",uri="/ticket/{ticketId}/detail-v2/{detailId}"} 1`,
		`ticket_detail_cache_total{lang="go",source="local"} 0`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics missing %s", want)
		}
	}
}
