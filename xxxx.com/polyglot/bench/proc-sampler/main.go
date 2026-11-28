// proc-sampler: exporter CPU/RSS/threads theo cổng cho benchmark polyglot.
//
//	GET :9300/metrics          -> bench_process_{cpu_percent,rss_bytes,threads}{lang}
//	GET :9300/sample?lang=java -> {"cpu":<float>,"rss":<int bytes>}; 404 nếu không có process
package main

import (
	"log"
	"net/http"
	"time"
)

// Map cổng -> lang cố định (Global Constraints).
var portLang = map[int]string{
	1122: "java",
	1123: "go",
	1124: "rust",
	1125: "dotnet",
}

const (
	listenAddr = ":9300"
	interval   = time.Second
)

func main() {
	s := newSampler(portLang)
	s.tick()
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for range t.C {
			s.tick()
		}
	}()
	log.Printf("proc-sampler listening on %s", listenAddr)
	log.Fatal(http.ListenAndServe(listenAddr, s.handler()))
}
