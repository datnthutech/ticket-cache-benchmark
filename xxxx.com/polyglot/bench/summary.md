# Polyglot benchmark — summary

Mỗi dòng do `polyglot/bench/run-bench.sh <lang>` append (chế độ tải tối đa, hot key
`GET /ticket/1/detail-v2/1`). Số chính là **wrk** (req/s, p50/p95/p99 ms, err% từ `jmeter/wrk/report.lua`);
JMeter là cột riêng (req/s gồm cả ramp-up, p95 ms). CPU% (800 = 8 nhân bận hết) và RSS lấy từ
proc-sampler mỗi 1s trong lúc wrk đo chính (không tính warm-up). Output thô: `results/<lang>-<timestamp>/`.

| time | lang | conns | wrk req/s | wrk p50 ms | wrk p95 ms | wrk p99 ms | wrk err% | JMeter req/s | JMeter p95 ms | CPU avg% | CPU max% | RSS max MB |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
