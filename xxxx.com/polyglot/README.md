# Polyglot benchmark — ticket detail V2

> Hướng dẫn đầy đủ cách chạy app và đo với từng tùy chọn: [BENCHMARK_GUIDE.md](../BENCHMARK_GUIDE.md).

So sánh luồng `GET /ticket/{ticketId}/detail-v2/{detailId}` (L1 + Redis + lock + MySQL) của Java
Spring Boot với bản viết lại bằng Go, Rust, .NET. Thiết kế:
`docs/superpowers/specs/2026-11-28-polyglot-ticket-detail-benchmark-design.md` (ở gốc repo).

## Cổng

| App | Cổng | Thư mục |
|---|---|---|
| Java (Spring Boot, `xxxx-start`) | 1122 | `../xxxx-start` |
| Go | 1123 | `go/` |
| Rust | 1124 | `rust/` |
| .NET | 1125 | `dotnet/` |
| proc-sampler (CPU%/RSS) | 9300 | `bench/proc-sampler/` |

Mỗi lần đo chỉ để **1 app** LISTEN trên 1122..1125.

## Hạ tầng

Docker dev đang chạy: MySQL `localhost:3316/vetautet` (root/root1234, container `pre-event-mysql`),
Redis `127.0.0.1:6319`.

## Chạy Java cho benchmark

```bash
polyglot/bench/start-java.sh          # build bằng JDK 21, in PID; log: polyglot/bench/results/java.log
kill "$(cat polyglot/bench/results/java.pid)"   # dừng
```

Script không sửa file nguồn Java; nó chỉ thêm cờ:
`--spring.jackson.serialization.indent-output=false` (JSON compact như các app khác) và
bucket histogram `http.server.requests` 100us..1s. Cần JDK 21 (`/usr/libexec/java_home -v 21`).

## Contract check

```bash
polyglot/contract/check.sh <port>     # exit 0 + "PASS 4/4" khi khớp; exit 1 + diff khi lệch
```

Golden JSON (`contract/golden/`) lấy từ Java với 4 case: detail 1-1, detail 1-3 (sold out),
1-999999 (404), `abc` (400). Kiểm: HTTP status, body không có `\n`, tập key + kiểu JSON đệ quy,
giá trị mọi field (trừ `timestamp`, `onSale`, `saleStartTime`, `saleEndTime`); 3 field datetime
kiểm regex `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?$`. Riêng detail 1-1, `saleStartTime` /
`saleEndTime` so với giá trị trong MySQL (qua `docker exec pre-event-mysql`) để bắt lệch timezone.
Case 400 chỉ so status, `code`, và `message` bắt đầu bằng `Invalid value for '`.

Mọi app phải pass contract check trước khi đo.
