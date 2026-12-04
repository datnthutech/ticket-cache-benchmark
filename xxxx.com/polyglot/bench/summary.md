# Polyglot benchmark — summary

Mỗi dòng do `polyglot/bench/run-bench.sh <lang>` append (chế độ tải tối đa, hot key
`GET /ticket/1/detail-v2/1`). Số chính là **wrk** (req/s, p50/p95/p99 ms, err% từ `jmeter/wrk/report.lua`);
JMeter là cột riêng (req/s gồm cả ramp-up, p95 ms, err%). CPU% (800 = 8 nhân bận hết) và RSS lấy từ
proc-sampler mỗi 1s trong lúc wrk đo chính (không tính warm-up; bỏ mẫu đầu vì nó vắt qua ranh giới
warm-up/đo). `⚠ low-samples` ở CPU avg = ít hơn 0.8 × số giây đo mẫu. Output thô: `results/<lang>-<timestamp>/`.

| time | lang | conns | wrk req/s | wrk p50 ms | wrk p95 ms | wrk p99 ms | wrk err% | JMeter req/s | JMeter p95 ms | JMeter err% | CPU avg% | CPU max% | RSS max MB |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 2026-11-28T14:49:43+07:00 | java | 200 | 38104.70 | 5.07 | 6.17 | 8.99 | 0.00 | 37692.76 | 8.00 | 0.00 | 362.8 | 378.0 | 457.0 |
| 2026-11-28T14:52:50+07:00 | java | 200 | 38124.38 | 5.09 | 5.97 | 8.36 | 0.00 | 37904.91 | 8.00 | 0.00 | 369.3 | 392.5 | 459.1 |
| 2026-11-28T14:55:56+07:00 | java | 200 | 38252.71 | 5.04 | 6.09 | 9.66 | 0.00 | 36804.46 | 8.00 | 0.00 | 367.0 | 390.0 | 422.1 |
| 2026-11-28T14:59:46+07:00 | go | 200 | 51441.71 | 3.80 | 4.33 | 6.09 | 0.00 | 50570.71 | 6.00 | 0.00 | 298.6 | 316.4 | 40.8 |
| 2026-11-28T15:03:05+07:00 | go | 200 | 51773.16 | 3.79 | 4.30 | 5.93 | 0.00 | 51860.31 | 5.00 | 0.00 | 296.7 | 312.9 | 39.7 |
| 2026-11-28T15:06:24+07:00 | go | 200 | 52690.91 | 3.73 | 4.28 | 6.64 | 0.00 | 52402.35 | 6.00 | 0.00 | 281.9 | 313.8 | 38.6 |
| 2026-11-28T15:10:18+07:00 | rust | 200 | 64879.21 | 3.00 | 3.43 | 3.86 | 0.00 | 55763.51 | 4.00 | 0.00 | 204.2 | 208.8 | 24.4 |
| 2026-11-28T15:13:39+07:00 | rust | 200 | 65337.20 | 2.98 | 3.40 | 3.92 | 0.00 | 55214.00 | 4.00 | 0.00 | 204.3 | 207.9 | 32.1 |
| 2026-11-28T15:16:59+07:00 | rust | 200 | 64932.57 | 3.00 | 3.43 | 3.96 | 0.00 | 53743.76 | 5.00 | 0.00 | 204.2 | 213.9 | 30.3 |
| 2026-11-28T15:20:51+07:00 | dotnet | 200 | 60539.56 | 3.20 | 3.86 | 5.23 | 0.00 | 53072.34 | 5.00 | 0.00 | 353.2 | 378.7 | 118.2 |
| 2026-11-28T15:24:11+07:00 | dotnet | 200 | 61019.89 | 3.20 | 3.74 | 4.69 | 0.00 | 53506.05 | 5.00 | 0.00 | 355.4 | 377.8 | 73.8 |
| 2026-11-28T15:27:31+07:00 | dotnet | 200 | 61027.61 | 3.17 | 3.82 | 5.27 | 0.00 | 53853.94 | 5.00 | 0.00 | 346.1 | 375.4 | 91.8 |

## Kết quả (median của 3 lượt, 2026-11-28)

Máy: Apple M1 Pro 8 nhân / 16 GB, macOS. App, wrk/JMeter, MySQL và Redis (Docker) chạy **chung một máy**.
Kịch bản A: 1 hot key `/ticket/1/detail-v2/1`, ~100% trúng L1. 200 kết nối (wrk `-t4 -c200`), đo 60s
sau 30s warm-up, mỗi lần chỉ bật 1 app. Mức 200 kết nối được kiểm bằng bước dò ở `sweep.md`: không ngôn ngữ nào trong 4
tăng quá 5% khi vượt 200.

| | wrk req/s | so với Java | p50 ms | p95 ms | p99 ms | CPU avg | req/s trên 1 nhân CPU | RSS max | JMeter req/s |
|---|---|---|---|---|---|---|---|---|---|
| Java 21 (Spring MVC/Tomcat) | 38,124 | 1.00× | 5.07 | 6.09 | 8.99 | 367% | 10,388 | 457 MB | 37,693 |
| Go 1.27 (net/http) | 51,773 | 1.36× | 3.79 | 4.30 | 6.09 | 297% | 17,450 | 40 MB | 51,860 |
| .NET 11 (Minimal API/Kestrel) | 61,020 | 1.60× | 3.20 | 3.82 | 5.23 | 353% | 17,276 | 92 MB | 53,506 |
| Rust 1.100 (axum/tokio) | 64,933 | 1.70× | 3.00 | 3.43 | 3.92 | 204% | 31,799 | 30 MB | 55,214 |

Error rate là 0% ở tất cả 12 lượt (cả wrk và JMeter). Sau 3 lượt, `ticket_detail_cache_total{source="db"}` = 5
ở cả 4 app. Trong đó hot key chỉ xuống DB 1 lần; phần còn lại là các key khác do `check.sh` gọi trước mỗi lượt.
`db_fallback` = 0.

**Cách đọc kết quả, và những giới hạn cần biết:**
- **Số req/s của các app nhanh bị máy tạo tải giới hạn.** Không app nào dùng hết 8 nhân CPU: Rust chỉ dùng
  khoảng 2 nhân, vì wrk (4 thread), JMeter và Docker chạy chung máy. Trần req/s thật của Rust, và có thể của
  .NET, còn cao hơn số đo được. Muốn so hiệu quả công bằng hơn thì xem cột **req/s trên 1 nhân CPU** (= req/s ÷ CPU).
- **JMeter thấp hơn wrk 12–17% với Rust và .NET (median: .NET 12%, Rust 15%).** Lý do: JMeter tốn CPU nhiều hơn wrk, và req/s của JMeter
  tính cả 5s ramp-up. run-bench đã cảnh báo trường hợp này.
- **Cùng thuật toán, nhưng mỗi ngôn ngữ dùng thư viện riêng.** L1: Caffeine / otter / MemoryCache / moka.
  Go, Rust, .NET tạo sẵn counter khi khởi động; Java V2 tra counter ở mỗi request (ruling R6, theo JFR chỉ
  chiếm ~1% CPU). .NET tái dùng buffer serialize theo từng thread.
- **Sửa sau khi đo (2026-12-04):** app Rust không khởi động được ngay sau khi MySQL restart (thiếu feature
  `mysql-rsa` của sqlx). Bản sửa chỉ ảnh hưởng bước đăng nhập MySQL; số trong bảng đo trước bản sửa.
- **Histogram latency trên Grafana dùng chung 67 bucket của Java** (`contract/latency-buckets.txt`), nên
  percentile trên dashboard `polyglot-compare` so trực tiếp được giữa các ngôn ngữ.
