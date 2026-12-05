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

## Lượt đo lại 2026-12-05 (đã tắt app nặng)

**Máy đo:** MacBook Pro 14-inch 2021 (`MacBookPro18,3`), chip Apple M1 Pro 8 nhân (6 hiệu năng + 2 tiết kiệm điện),
RAM 16 GB, macOS Golden Gate 27.0.1. JDK 21.0.8 (Corretto), Go 1.27.1, Rust 1.100.1, .NET SDK 11.0.100, wrk 4.2.0,
JMeter 5.6.3, Docker 29.7.2 (máy ảo 8 CPU, khoảng 2 GB RAM).

Cùng cấu hình với lần 2026-11-28 (200 kết nối, warm-up 30s, đo 60s, 3 lượt mỗi ngôn ngữ, mỗi lúc 1 app), gồm bản sửa
`mysql-rsa` của Rust. Error 0% ở cả 12 lượt; chênh lệch wrk req/s giữa 3 lượt của mỗi ngôn ngữ không quá 1.3%.
macOS vẫn chạy nền XProtect/Spotlight ở một số thời điểm. Một lượt đo trước đó trong cùng ngày bị nhiễu do tải nền nên không đưa vào đây.

| time | lang | conns | wrk req/s | wrk p50 ms | wrk p95 ms | wrk p99 ms | wrk err% | JMeter req/s | JMeter p95 ms | JMeter err% | CPU avg% | CPU max% | RSS max MB |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 2026-12-05T11:44:15+07:00 | java | 200 | 38846.41 | 5.03 | 5.68 | 7.80 | 0.00 | 41808.45 | 6.00 | 0.00 | 384.5 | 407.1 | 684.8 |
| 2026-12-05T11:47:33+07:00 | java | 200 | 38619.67 | 5.07 | 5.70 | 7.92 | 0.00 | 40898.21 | 7.00 | 0.00 | 382.0 | 399.5 | 757.1 |
| 2026-12-05T11:50:51+07:00 | java | 200 | 38603.40 | 5.06 | 5.71 | 8.01 | 0.00 | 41764.58 | 7.00 | 0.00 | 383.0 | 395.1 | 745.8 |
| 2026-12-05T11:54:48+07:00 | go | 200 | 52896.16 | 3.74 | 4.09 | 4.85 | 0.00 | 56679.22 | 5.00 | 0.00 | 309.6 | 325.8 | 42.9 |
| 2026-12-05T11:58:19+07:00 | go | 200 | 52787.90 | 3.75 | 4.09 | 4.82 | 0.00 | 57022.92 | 4.00 | 0.00 | 310.2 | 322.4 | 45.4 |
| 2026-12-05T12:01:50+07:00 | go | 200 | 53330.02 | 3.70 | 4.06 | 4.85 | 0.00 | 55842.18 | 5.00 | 0.00 | 304.9 | 320.5 | 47.0 |
| 2026-12-05T12:05:48+07:00 | rust | 200 | 65554.68 | 2.99 | 3.34 | 3.56 | 0.00 | 57498.15 | 4.00 | 0.00 | 208.1 | 212.7 | 23.2 |
| 2026-12-05T12:09:20+07:00 | rust | 200 | 65726.23 | 2.98 | 3.32 | 3.55 | 0.00 | 57624.48 | 4.00 | 0.00 | 205.3 | 208.6 | 33.3 |
| 2026-12-05T12:12:52+07:00 | rust | 200 | 65606.70 | 2.99 | 3.34 | 3.56 | 0.00 | 57530.81 | 4.00 | 0.00 | 205.6 | 218.4 | 35.7 |
| 2026-12-05T12:16:48+07:00 | dotnet | 200 | 61672.58 | 3.18 | 3.65 | 4.49 | 0.00 | 55010.27 | 4.00 | 0.00 | 367.6 | 380.1 | 163.4 |
| 2026-12-05T12:20:17+07:00 | dotnet | 200 | 61235.21 | 3.20 | 3.66 | 4.51 | 0.00 | 54829.84 | 4.00 | 0.00 | 372.1 | 381.8 | 173.5 |
| 2026-12-05T12:23:46+07:00 | dotnet | 200 | 60896.79 | 3.22 | 3.64 | 4.42 | 0.00 | 54509.02 | 4.00 | 0.00 | 377.9 | 394.9 | 180.9 |

| median 3 lượt | wrk req/s | so với Java | p50 ms | p95 ms | p99 ms | CPU avg | req/s trên 1 nhân CPU | RSS max | JMeter req/s |
|---|---|---|---|---|---|---|---|---|---|
| Java | 38,620 | 1.00× | 5.06 | 5.70 | 7.92 | 383% | 10,083 | 746 MB | 41,765 |
| Go | 52,896 | 1.37× | 3.74 | 4.09 | 4.85 | 310% | 17,085 | 45 MB | 56,679 |
| .NET | 61,235 | 1.59× | 3.20 | 3.65 | 4.49 | 372% | 16,457 | 174 MB | 54,830 |
| Rust | 65,607 | 1.70× | 2.99 | 3.34 | 3.56 | 206% | 31,910 | 33 MB | 57,531 |

Khác với lần 2026-11-28 (chưa rõ nguyên nhân): RSS max của Java (457 → 746 MB) và .NET (92 → 174 MB) cao hơn;
JMeter req/s của Java và Go cao hơn wrk khoảng 7–8%.
