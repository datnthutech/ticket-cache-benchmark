# Hướng dẫn chạy app và đo benchmark (Java / Go / Rust / .NET)

Mọi lệnh chạy từ thư mục `xxxx.com/`.

## Máy dùng để đo số liệu tham chiếu (2026-12-05)

| Mục | Cấu hình |
|---|---|
| Máy | MacBook Pro 14-inch 2021 (`MacBookPro18,3`) |
| Chip | Apple M1 Pro, 8 nhân (6 hiệu năng + 2 tiết kiệm điện) |
| RAM | 16 GB |
| Hệ điều hành | macOS Golden Gate 27.0.1 |
| Runtime | JDK 21.0.8 (Corretto), Go 1.27.1, Rust 1.100.1, .NET SDK 11.0.100 |
| Công cụ | wrk 4.2.0, JMeter 5.6.3, Docker 29.7.2 (máy ảo 8 CPU, khoảng 2 GB RAM) |

App chạy trực tiếp trên macOS; MySQL, Redis, Prometheus và Grafana chạy trong Docker; công cụ tạo tải chạy cùng máy.
Máy khác cấu hình sẽ cho số khác, nên chỉ so sánh các lượt đo trên cùng một máy.

## Chọn cách đo

| Bạn muốn | Dùng | Đo được app nào |
|---|---|---|
| So sánh 4 ngôn ngữ (wrk + JMeter + CPU/RAM, tự ghi bảng) | [`polyglot/bench/run-bench.sh`](#4-đo-trọn-bộ-bằng-run-benchsh-khuyên-dùng) | Java, Go, Rust, .NET (`detail-v2`) |
| Chỉ chạy JMeter, tự chọn mọi tham số | [lệnh `jmeter` trực tiếp](#5-chỉ-chạy-jmeter) | mọi app, mọi endpoint `detail*` |
| JMeter nhanh cho API Java đọc thẳng DB | `jmeter/scripts/run-jmeter.sh` | chỉ Java, chỉ `detail` (v1) |
| Chỉ chạy wrk, URL bất kỳ | [`jmeter/scripts/run-wrk.sh`](#6-chỉ-chạy-wrk) | mọi app, mọi URL |

## 0. Cài đặt (1 lần)

```bash
brew install wrk jmeter maven go rustup
brew install --cask dotnet-sdk      # cần sudo
rustup default stable
```

Java cần JDK 21 (`/usr/libexec/java_home -v 21` phải in ra đường dẫn).

## 1. Bật hạ tầng

```bash
docker compose -p environment -f environment/docker-compose-dev.yml up -d
docker compose -p environment -f environment/docker-compose-dev.yml ps    # chờ mysql "healthy"
```

| Dịch vụ | Địa chỉ |
|---|---|
| MySQL | `localhost:3316`, database `vetautet`, root / root1234 |
| Redis | `127.0.0.1:6319` |
| Prometheus | http://localhost:9090 (Status → Targets) |
| Grafana | http://localhost:3000 (admin / admin1234), dashboard `polyglot-compare` và `ticket-service-overview` |

Tắt: thay `up -d` bằng `stop`.

## 2. Build (sau khi clone hoặc sửa code)

```bash
(cd polyglot/go && go build -o bin/server ./cmd/server)
(cd polyglot/rust && PATH="/opt/homebrew/opt/rustup/bin:$PATH" cargo build --release)
(cd polyglot/dotnet && DOTNET_ROOT=/usr/local/share/dotnet /usr/local/share/dotnet/dotnet publish src/TicketBench -c Release -o out)
(cd polyglot/bench/proc-sampler && go build -o proc-sampler .)
```

.NET gọi bằng đường dẫn đầy đủ vì `dotnet` trong PATH có thể là SDK cũ (`~/.dotnet`).
Java không cần build trước: `start-java.sh` tự build.

## 3. Chạy app

**Khi đo, chỉ bật 1 app** trong các cổng 1122–1125. Mỗi lệnh dưới đây chiếm 1 terminal (Ctrl+C để dừng),
trừ Java chạy nền.

| App | Cổng | Lệnh |
|---|---|---|
| Java | 1122 | `polyglot/bench/start-java.sh` |
| Go | 1123 | `(cd polyglot/go && ./bin/server)` |
| Rust | 1124 | `(cd polyglot/rust && ./target/release/ticketbench)` |
| .NET | 1125 | `(cd polyglot/dotnet && DOTNET_ROOT=/usr/local/share/dotnet /usr/local/share/dotnet/dotnet out/TicketBench.dll)` |

- Dừng Java: `kill "$(cat polyglot/bench/results/java.pid)"`. Log: `polyglot/bench/results/java.log`.
- Dừng app theo cổng: `kill $(lsof -nP -iTCP:1123 -sTCP:LISTEN -t)`.
- Đổi cấu hình Go/Rust/.NET bằng biến môi trường `PORT`, `DB_DSN`, `REDIS_ADDR`.
- Chạy Java từ IntelliJ vẫn dùng được cho wrk/JMeter lẻ, nhưng `run-bench.sh` cần `start-java.sh`
  (JSON compact). Khi load test nhớ giữ `spring.jpa.show-sql=false`.

Kiểm tra app:

```bash
curl http://localhost:1123/ticket/1/detail-v2/1     # đổi cổng theo app
polyglot/contract/check.sh 1123                     # phải in PASS 4/4
```

Endpoint:

| Endpoint | Ý nghĩa | App |
|---|---|---|
| `/ticket/{t}/detail/{d}` | đọc thẳng MySQL (v1) | Java |
| `/ticket/{t}/detail-v2/{d}` | L1 → Redis → lock → MySQL | cả 4 |
| `/ticket/{t}/detail-v3/{d}` | v2 tối ưu đường trúng L1 | Java |
| `/ticket`, `/ticket/{t}` | danh sách / 1 ticket kèm item | Java |

## 4. Đo trọn bộ bằng `run-bench.sh` (khuyên dùng)

Terminal 1, bật bộ lấy mẫu CPU/RAM (cổng 9300) và để chạy:

```bash
(cd polyglot/bench/proc-sampler && ./proc-sampler)
```

Terminal 2, bật **1 app** (mục 3). Terminal 3:

```bash
polyglot/bench/run-bench.sh go          # java | go | rust | dotnet
```

Script chạy lần lượt: kiểm cổng → contract check → warm-up bằng wrk → đo wrk (lấy mẫu CPU/RAM) →
JMeter → thêm 1 dòng vào `polyglot/bench/summary.md`.

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `CONNS` | 200 | số kết nối wrk |
| `THREADS` | 4 | số thread wrk |
| `DURATION` | 60s | thời gian đo của wrk và của JMeter (`30s`, `2m`, `90`) |
| `WARMUP` | 30s | warm-up, không tính vào kết quả |
| `JMETER_THREADS` | bằng `CONNS` | số user JMeter |
| `JMETER_RAMPUP` | 5 | giây tăng dần user JMeter |
| `HEAP` | `-Xms1g -Xmx2g` | heap của JMeter |

```bash
polyglot/bench/run-bench.sh rust                                   # cấu hình chuẩn đã dùng cho bảng kết quả
CONNS=500 polyglot/bench/run-bench.sh rust                         # đổi số kết nối
DURATION=2m WARMUP=60s polyglot/bench/run-bench.sh java            # đo lâu hơn
DURATION=10s WARMUP=5s polyglot/bench/run-bench.sh go              # chạy thử nhanh (số không dùng để so sánh)
CONNS=1000 JMETER_THREADS=200 JMETER_RAMPUP=10 polyglot/bench/run-bench.sh dotnet
for c in 50 200 500 1000; do CONNS=$c DURATION=30s WARMUP=15s polyglot/bench/run-bench.sh go; done   # dò số kết nối
```

Lưu ý:
- Mỗi lần chạy đều **ghi thêm dòng vào `summary.md`** (file được commit). Chạy thử hoặc dò xong thì
  chuyển dòng sang `sweep.md` hoặc bỏ đi: `git checkout polyglot/bench/summary.md`
  (lệnh này bỏ mọi thay đổi chưa commit của file).
- `run-bench.sh` chỉ đo hot key `/ticket/1/detail-v2/1`. Muốn endpoint hoặc ID khác thì dùng mục 5, 6.
- So sánh 4 ngôn ngữ: đo từng app, mỗi app 3 lượt, lấy median.

Output của mỗi lượt nằm ở `polyglot/bench/results/<lang>-<ngày-giờ>/`:
`wrk.txt`, `results.jtl`, `jmeter-report/index.html`, `samples.jsonl`, `row.txt`, `warnings.txt`.

## 5. Chỉ chạy JMeter

Test plan: `jmeter/test-plans/ticket-detail.jmx`.

### 5.1 Lệnh trực tiếp (mọi app)

```bash
OUT=jmeter/results/run-$(date +%Y%m%d-%H%M%S); mkdir -p "$OUT"
HEAP="-Xms1g -Xmx2g" jmeter -n -t jmeter/test-plans/ticket-detail.jmx \
  -Jhost=localhost -Jport=1123 -Jendpoint=detail-v2 -JticketId=1 -JdetailId=1 \
  -Jthreads=200 -Jrampup=5 -Jduration=60 \
  -l "$OUT/results.jtl" -j "$OUT/jmeter.log" -e -o "$OUT/report"
open "$OUT/report/index.html"
```

| Tham số | Mặc định | Ý nghĩa |
|---|---|---|
| `-Jhost` | localhost | máy chạy app |
| `-Jport` | 1122 | 1122 Java, 1123 Go, 1124 Rust, 1125 .NET |
| `-Jendpoint` | `detail` | `detail`, `detail-v2`, `detail-v3` (xem bảng endpoint) |
| `-JticketId`, `-JdetailId` | 1, 1 | ID cần gọi; ID không tồn tại trả 404 và bị tính là lỗi |
| `-Jthreads` | 200 | số user đồng thời |
| `-Jrampup` | 10 | giây để bật đủ user |
| `-Jduration` | 120 | tổng thời gian chạy (giây), gồm cả ramp-up |
| `-n` | | non-GUI, luôn dùng khi đo tải |
| `-l`, `-j` | | file kết quả thô, file log |
| `-e -o <dir>` | | sinh HTML report; `<dir>` phải trống hoặc chưa tồn tại |

Các kịch bản hay dùng (thay các dòng `-J` ở lệnh trên):

```bash
# Smoke test
-Jport=1123 -Jendpoint=detail-v2 -Jthreads=10 -Jrampup=1 -Jduration=10
# Tải chuẩn
-Jport=1124 -Jendpoint=detail-v2 -Jthreads=200 -Jrampup=5 -Jduration=60
# Stress
-Jport=1125 -Jendpoint=detail-v2 -Jthreads=1000 -Jrampup=30 -Jduration=120
# So v1 / v2 / v3 trên Java (đổi endpoint, giữ nguyên tham số khác)
-Jport=1122 -Jendpoint=detail    -Jthreads=200 -Jrampup=5 -Jduration=60
-Jport=1122 -Jendpoint=detail-v3 -Jthreads=200 -Jrampup=5 -Jduration=60
```

### 5.2 `run-jmeter.sh` (chỉ Java, endpoint `detail`)

```bash
./jmeter/scripts/run-jmeter.sh                                    # 200 user, ramp-up 10s, 120s
THREADS=2000 RAMPUP=30 DURATION=120 ./jmeter/scripts/run-jmeter.sh
TICKET_ID=1 DETAIL_ID=2 ./jmeter/scripts/run-jmeter.sh
NO_OPEN=1 ./jmeter/scripts/run-jmeter.sh                          # không tự mở report
```

Biến: `HOST`, `PORT`, `TICKET_ID`, `DETAIL_ID`, `THREADS`, `RAMPUP`, `DURATION`, `PLAN`, `HEAP`, `NO_OPEN`.
Script không truyền `endpoint` và kiểm tra trước bằng URL `/detail/`, nên không dùng được cho
`detail-v2` hay app Go/Rust/.NET.

### 5.3 GUI (chỉ để sửa plan, không dùng để đo)

```bash
jmeter -t jmeter/test-plans/ticket-detail.jmx
```

## 6. Chỉ chạy wrk

```bash
URL=http://localhost:1123/ticket/1/detail-v2/1 THREADS=4 CONNS=200 DURATION=60s ./jmeter/scripts/run-wrk.sh
```

| Biến | Mặc định |
|---|---|
| `URL` | `http://localhost:1122/ticket/1/detail/1` |
| `THREADS` | 12 |
| `CONNS` | 2000 |
| `DURATION` | 2m |

Mặc định (2000 kết nối) là mức stress, dễ có socket error (xem `jmeter/README.md`). Kết quả lưu ở `jmeter/results/`.

## 7. Theo dõi và đọc kết quả

- Grafana `polyglot-compare`: biến `lang` chọn `java`, `go`, `rust`, `dotnet`.
- Tỉ lệ trúng cache: `curl -s localhost:1123/metrics | grep ticket_detail_cache_total`
  (Java: `localhost:1122/actuator/prometheus`).
- CPU/RAM tức thời (cần proc-sampler): `curl -s "localhost:9300/sample?lang=go"`.

| Chỉ số | Ý nghĩa |
|---|---|
| req/s | thông lượng |
| p50 / p95 / p99 | 50 / 95 / 99% request nhanh hơn mức này |
| err% | tỉ lệ lỗi; khác 0 thì xem lại trước khi tin số req/s |
| CPU % | 800 = 8 nhân bận hết |
| req/s ÷ (CPU/100) | req/s trên 1 nhân, công bằng hơn khi máy tạo tải là nút cổ chai |

Để số đo so được với nhau: tắt bớt Chrome và app nặng, không dùng máy lúc đo, giữ nguyên tham số giữa các app.
App, wrk/JMeter và Docker chạy chung một máy nên app nhanh bị giới hạn bởi máy tạo tải.
Kết quả đã đo: [`polyglot/bench/summary.md`](polyglot/bench/summary.md), dò kết nối:
[`polyglot/bench/sweep.md`](polyglot/bench/sweep.md).

## Lỗi thường gặp

| Thông báo | Cách xử lý |
|---|---|
| `cần đúng 1 cổng LISTEN là ...` | tắt app khác, bật đúng app cần đo; nếu app vừa bật đã thoát thì xem log của nó |
| `proc-sampler không chạy` | bật proc-sampler (mục 4) |
| `contract check thất bại` với Java | chạy Java bằng `start-java.sh`, không chạy từ IDE |
| app không kết nối được MySQL/Redis | kiểm tra container (mục 1) |
| JMeter báo thư mục report không trống | đổi `OUT` sang thư mục mới |
| cảnh báo `JMeter có thể đang là nút cổ chai` | lấy wrk làm số chính |
