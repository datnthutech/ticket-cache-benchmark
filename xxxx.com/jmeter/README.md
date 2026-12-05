# Performance test (JMeter + wrk)

> Hướng dẫn đầy đủ cách chạy app và đo với từng tùy chọn: [BENCHMARK_GUIDE.md](../BENCHMARK_GUIDE.md).

```
jmeter/
├── test-plans/ticket-detail.jmx   # JMeter test plan: GET /ticket/{ticketId}/detail/{detailId}
├── scripts/run-jmeter.sh          # chạy JMeter non-GUI + sinh HTML report
├── scripts/run-wrk.sh             # wrapper wrk (ulimit, check app, percentile, lưu kết quả)
├── wrk/report.lua                 # in thêm P50..P99.9, error rate
└── results/                       # output (đã .gitignore)
```

## 0. Cài đặt (1 lần)

```bash
brew install wrk jmeter
```

## 1. Chuẩn bị

```bash
docker-compose -f environment/docker-compose-dev.yml up -d   # MySQL :3316, Redis :6319, Grafana :3000
# Chạy StartApplication trong IntelliJ (port 1122)
curl http://localhost:1122/ticket/1/detail/1                 # phải trả về code 200
```

> Khi load test, nên tắt `spring.jpa.show-sql` (log SQL mỗi request làm chậm đáng kể):
> VM option / Program argument: `--spring.jpa.show-sql=false`

## 2. wrk

```bash
# Lệnh gốc (nhớ nâng ulimit trong cùng terminal)
ulimit -n 65536
wrk -t12 -c2000 -d2m http://localhost:1122/ticket/1/detail/1

# Hoặc dùng wrapper (tự ulimit + --latency + lưu file vào results/)
./jmeter/scripts/run-wrk.sh
THREADS=8 CONNS=500 DURATION=30s ./jmeter/scripts/run-wrk.sh
URL=http://localhost:1122/ticket/1 ./jmeter/scripts/run-wrk.sh
```

## 3. JMeter

```bash
./jmeter/scripts/run-jmeter.sh                                   # 200 users, 120s
THREADS=2000 RAMPUP=30 DURATION=120 ./jmeter/scripts/run-jmeter.sh
TICKET_ID=1 DETAIL_ID=2 ./jmeter/scripts/run-jmeter.sh
NO_OPEN=1 ./jmeter/scripts/run-jmeter.sh                         # không tự mở report
```

Mở GUI để chỉnh plan (chỉ dùng GUI để sửa, **không** dùng GUI để chạy tải):

```bash
jmeter -t jmeter/test-plans/ticket-detail.jmx
```

## 4. Đọc kết quả

| Chỉ số | Ý nghĩa |
|---|---|
| Requests/sec (RPS) | Throughput |
| P50 / P99 latency | 50% / 99% request nhanh hơn mức này — P99 quan trọng hơn Avg |
| Socket errors `connect/read/write` | Server không nhận kịp kết nối (backlog đầy, Tomcat hết thread) |
| `Non-2xx` | App trả lỗi (500, 404...) |

Theo dõi song song trên Grafana: http://localhost:3000 (admin / admin1234).

## 5. Vì sao -c2000 có socket errors?

- Tomcat mặc định `threads.max=200`, `accept-count=100` → 2000 kết nối đồng thời phải xếp hàng.
- macOS `kern.ipc.somaxconn` mặc định 128 → backlog tràn → `read/write` errors.
- Mỗi request đang query thẳng MySQL (Hikari pool 20) → DB là nút cổ chai.

Đó chính là bài toán cần giải tiếp: local cache → Redis → tuning Tomcat/Hikari, rồi đo lại để so sánh.
