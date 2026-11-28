# Polyglot benchmark: luồng ticket detail V2 trên Java, Go, Rust, .NET

Ngày: 2026-11-28 · Trạng thái: **đã duyệt** (2026-11-28)

## 1. Mục đích (why)

So sánh tổng quát **4 ngôn ngữ (Java, Go, Rust, .NET)** chạy **cùng một thuật toán** — luồng
`getTicketDetailByIdV2` hiện có trong Java — để thấy tốc độ và chi phí tài nguyên khác nhau thế nào.
Chỉ số: **req/s, latency (p50/p95/p99), CPU, RAM**. Kết quả hiển thị trên **Prometheus + Grafana**,
đo bằng **JMeter** giống project Java đang làm.

## 2. Goals / Non-goals / Anti-goals

**Goals**
- 3 app mới (Go, Rust, .NET) tái hiện đúng luồng V2 của Java, cùng API contract.
- Một bộ đo chung (script + sampler CPU/RAM) dùng y hệt cho cả 4 ngôn ngữ.
- Dashboard Grafana so sánh 4 ngôn ngữ theo label `lang`.
- Bảng tổng hợp kết quả trong `polyglot/bench/summary.md`.

**Non-goals**
- Không làm các endpoint khác (V1, V3, `/ticket`, `/ticket/{id}`) cho các ngôn ngữ mới.
- Không giữ cấu trúc DDD nhiều module ở các ngôn ngữ mới — mỗi app 1 project gọn, idiomatic.
- Không chạy trong Docker, không giới hạn CPU/RAM cho app.
- Không đo kịch bản nhiều key / cold start (chỉ kịch bản A).
- Không sửa code Java (chỉ thêm cờ khởi động khi benchmark, xem §6.7).

**Anti-goals** (dù chạy được vẫn coi là thất bại)
- Thuật toán khác nhau giữa các ngôn ngữ (bỏ bớt bước, đổi TTL, bỏ metric…) → so sánh vô nghĩa.
- Dùng framework/kỹ thuật "ăn gian benchmark" (raw socket, JSON viết tay, cache sẵn byte response).
- Số req/s bị giới hạn bởi máy tạo tải mà không phát hiện ra → 4 con số giống nhau, kết luận sai.
- CPU/RAM đo mỗi ngôn ngữ một kiểu.

## 3. Ràng buộc

- Máy: Apple M1 Pro 8 core / 16 GB, macOS. App chạy **native trên host**.
- **Mỗi lần đo chỉ bật 1 ngôn ngữ**, các app khác tắt.
- Hạ tầng dùng chung: `xxxx.com/environment/docker-compose-dev.yml` (MySQL :3316 db `vetautet`
  root/root1234, Redis :6319, Prometheus :9090, Grafana :3000).
- Toolchain hiện có: Go 1.27, vegeta, wrk, Docker, JDK. **Chưa có**: Rust (cần `rustup`), .NET 10 SDK
  (máy chỉ có SDK 6), JMeter. **User đã đồng ý cài bằng Homebrew** (`rustup`, `dotnet-sdk` 10, `jmeter`);
  việc cài làm ở bước đầu tiên của plan, trước khi giao việc song song cho subagent.
- Kịch bản tải: **A — 1 hot key** `GET /ticket/1/detail-v2/1` (~100% hit L1).

## 4. Approaches đã cân nhắc

| | Mô tả | Đánh đổi | Kết luận |
|---|---|---|---|
| Môi trường: Docker + giới hạn CPU/RAM | Mỗi app `cpus:2, memory:1g`, JMeter trong mạng Docker, cAdvisor | Công bằng, đo đồng nhất; số tuyệt đối thấp, overhead network Docker Desktop | User **không chọn** |
| Môi trường: native macOS, từng app một | Như Java hiện tại | req/s cao nhất; app tranh core với JMeter | **User chọn** |
| Tổ chức 1: thư mục/ngôn ngữ + bộ đo chung + sampler CPU/RAM | `polyglot/{go,rust,dotnet,bench}` | Phải viết sampler ~50 dòng; đo CPU/RAM đồng nhất | **User chọn** |
| Tổ chức 2: mỗi app tự xuất CPU/RAM | Dùng process metrics của từng runtime | Rust không có trên macOS; JVM/.NET đo khác nhau | Loại |
| Kịch bản B (nhiều key) / C (cold start) | Đo Redis path / stampede | — | User chỉ chọn **A** |

## 5. Thuật toán chuẩn (phải giống hệt ở cả 4 ngôn ngữ)

Nguồn: `xxxx-application/.../TicketDetailAppServiceImpl.java#getTicketDetailByIdV2`.

```
cacheKey = PREFIX + ticketId + ":" + detailId
1. getFromCache(cacheKey):
     L1 (in-process, max 10.000 entry, expireAfterWrite 10s) hit → count("local"), return
     L2 Redis GET → nếu có: count("redis"), đưa vào L1, return
2. cached != null → return cached.data   (data có thể null = "not found" đã cache)
3. lock = distributed lock "PRO_LOCK:TICKET:ITEM:{ticketId}:{detailId}"
   tryLock(wait 1s, lease 5s)
   - không lấy được → getFromCache lại; còn miss → loadFromDb(source="db_fallback")
4. double-check getFromCache → hit thì return
5. loadFromDb(source="db"):  SELECT ... FROM ticket_item WHERE id = detailId
                             → null nếu không có hoặc activity_id != ticketId
6. putToCache: Redis SET với TTL = data==null ? 60s : 10 phút + random(0..59)s ; L1 put
7. return; finally: unlock nếu lock còn thuộc về mình
8. data == null → HTTP 404 ResultMessage.error(404, "Ticket detail not found: ticketId=.., detailId=..")
```

- **Metric bắt buộc**: counter `ticket_detail_cache_total{source="local|redis|db|db_fallback"}`, tăng
  ở đúng các chỗ như Java (mỗi request hit L1 tăng 1 lần).
- **Giá trị cache Redis**: JSON `{"data": <TicketDetail|null>, "version": <epochMillis>}` như
  `TicketDetailCache`.
- **Lock**: Java dùng Redisson. Ngôn ngữ khác dùng thư viện lock Redis phổ biến của ngôn ngữ đó
  (SET NX PX + token, unlock bằng Lua so token). Ở kịch bản A lock gần như không bao giờ chạy, nên
  khác biệt cài đặt lock không ảnh hưởng kết quả — nhưng vẫn phải có và đúng.
- **Redis key prefix**: Java giữ `PRO_TICKET:ITEM:`. App mới dùng `PRO_TICKET:{lang}:ITEM:` để không
  đọc nhầm cache định dạng khác của ngôn ngữ khác (Redis sống 10 phút giữa các lần đo).
  Lock key tương tự `PRO_LOCK:TICKET:{lang}:ITEM:`. *(Quyết định của Claude.)*
- Log: chỉ log khi xuống DB (như Java), không log mỗi request.

## 6. Thiết kế

### 6.1 Cấu trúc thư mục

```
xxxx.com/polyglot/
  README.md                 cách chạy từng app + bộ đo
  contract/                 response mẫu (golden JSON) + script check contract
  go/                       app Go      — cổng 1123
  rust/                     app Rust    — cổng 1124
  dotnet/                   app .NET    — cổng 1125
  bench/
    run-bench.sh <lang>     java|go|rust|dotnet
    proc-sampler/           Go, xuất CPU%/RSS của PID đang LISTEN trên cổng
    summary.md              bảng so sánh, append sau mỗi lần đo
    results/                output thô (gitignore các file lớn: .jtl, report HTML)
```
Java giữ cổng **1122**.

### 6.2 API contract (cả 4 app)

- `GET /ticket/{ticketId}/detail-v2/{detailId}` → 200 / 404 / 400 (path không phải số).
- Body: `ResultMessage` = `{"code","message","data","timestamp"}`; `data` = TicketDetailDTO:
  `id, ticketId, name, description, stockInitial, stockAvailable, isStockPrepared, priceOriginal,
  priceFlash, saleStartTime, saleEndTime, status (INACTIVE|ACTIVE|CLOSED|UNKNOWN), soldOut, onSale`.
  - `ticketId` = `activity_id`; `status` map từ int 0/1/2, khác → UNKNOWN.
  - `soldOut` = stockAvailable <= 0; `onSale` = status==ACTIVE && !soldOut && start <= now < end
    (tính lại mỗi request, giờ local).
  - Datetime dạng ISO-8601 local không timezone như Jackson (`2026-11-28T10:00:00`); `timestamp` có
    phần thập phân giây.
- **JSON compact (không xuống dòng)** ở cả 4 app. Java chạy benchmark với
  `--spring.jackson.serialization.indent-output=false` (không sửa file). *(Quyết định của Claude —
  Java hiện pretty-print, nếu giữ thì Java chịu thêm chi phí mà app khác không có.)*
- `contract/check.sh <port>`: so field + kiểu + giá trị (bỏ qua `timestamp`, `onSale` có thể thay đổi
  theo thời gian) với golden JSON lấy từ Java. Mọi app phải pass trước khi đo.

### 6.3 Stack mỗi ngôn ngữ *(quyết định của Claude, framework phổ biến nhất, không ăn gian)*

| | HTTP | L1 | Redis + lock | MySQL | Metrics |
|---|---|---|---|---|---|
| Java (giữ nguyên) | Spring MVC / Tomcat 200 thread | Caffeine | Lettuce + Redisson | JPA / Hikari 20 | Micrometer |
| Go | `net/http` (1.22+ routing) | otter | go-redis + redsync | `database/sql` + go-sql-driver/mysql | prometheus/client_golang |
| Rust | axum + tokio (multi-thread) | moka (sync hoặc future) | fred (hoặc redis-rs) + lock tự viết SET NX/Lua | sqlx | prometheus hoặc metrics-exporter-prometheus |
| .NET 10 | ASP.NET Core Minimal API (Kestrel) | `Microsoft.Extensions.Caching.Memory` | StackExchange.Redis + RedLock.net | MySqlConnector (Dapper được phép) | prometheus-net.AspNetCore |

- Build release: Go `go build`, Rust `cargo build --release`, .NET `dotnet publish -c Release`
  (JIT mặc định, Server GC mặc định; không AOT).
- DB pool 20, Redis client mặc định của thư viện. Không cấu hình tuning đặc biệt ngoài mặc định
  production của framework.
- Mỗi app expose metrics ở `/metrics` với: counter cache ở §5, histogram latency HTTP
  `http_server_requests_seconds` (bucket đủ mịn cho sub-millisecond: 0.1ms → 1s), mọi series có label
  `lang="<go|rust|dotnet>"`. Java thêm label `lang="java"` qua relabel Prometheus.
- Config qua env var (host/port DB, Redis, cổng HTTP), default trỏ vào docker-compose-dev.

### 6.4 Đo CPU/RAM: `proc-sampler`

- Chương trình Go nhỏ, chạy trên host, cổng **9300**, `/metrics`.
- Mỗi 1s: với từng cổng trong {1122,1123,1124,1125}, tìm PID LISTEN (`lsof -nP -iTCP:<port> -sTCP:LISTEN`),
  đọc CPU% và RSS (dùng gopsutil hoặc `ps -o %cpu=,rss=`). Xuất:
  `bench_process_cpu_percent{lang}`, `bench_process_rss_bytes{lang}`, `bench_process_threads{lang}`.
  Cổng không có process → không xuất series.
- CPU% tính theo tổng core (800% = full 8 core).

### 6.5 Prometheus + Grafana

- `prometheus.yml`: thêm job `polyglot-go|rust|dotnet` (target `host.docker.internal:<port>`,
  `/metrics`, scrape 5s, label `lang`), job `proc-sampler` (:9300, scrape 2s), thêm label `lang=java`
  cho job springboot hiện có.
- Dashboard mới `polyglot-compare.json` trong thư mục provisioning hiện có: biến `lang` (multi),
  panel: req/s, p50/p95/p99, error rate, CPU%, RSS, cache source rate. Dashboard cũ giữ nguyên.

### 6.6 Bộ đo `run-bench.sh <lang>`

Chế độ đo: **chỉ tải tối đa** (closed-loop, nhiều connection) — user chốt. Không có chế độ fixed-rate.

**Nguồn số cho bảng so sánh** (user duyệt): số **wrk** là số chính trong `summary.md`/README;
**JMeter luôn chạy** và được báo cáo ở cột riêng + HTML report. Lý do: JMeter chạy chung 8 core với app
nên dễ thành nút cổ chai ở >30k req/s.

1. Map lang → cổng; curl kiểm tra 200 + chạy `contract/check.sh`; dừng nếu response có xuống dòng
   (Java chưa bật cờ benchmark).
2. Kiểm tra không có app ngôn ngữ khác đang LISTEN (chỉ 1 ngôn ngữ mỗi lần) — có thì dừng.
3. Warm-up 30s (wrk, quan trọng cho JIT của Java/.NET).
4. **JMeter** (công cụ chính): dùng lại `jmeter/test-plans/ticket-detail.jmx`, tham số hoá thêm
   `port` và path `detail-v2`, non-GUI, HTML report. Mặc định threads/duration lấy từ env như
   `run-jmeter.sh`.
5. **wrk** (kiểm tra chéo trần): cùng URL, cùng số connection, `--latency`.
6. Trong suốt bài đo, đọc sampler để lấy CPU% trung bình/max và RSS max.
7. Append một dòng vào `summary.md`: thời gian, lang, tool, connections, req/s, p50/p95/p99, error %,
   CPU avg/max, RSS max. Lưu output thô vào `results/<lang>-<timestamp>/`.
8. In cảnh báo khi req/s wrk > JMeter 20% trở lên ("JMeter có thể đang là nút cổ chai").

Thứ tự đo khuyến nghị: mỗi ngôn ngữ ≥ 3 lần, lấy median.

### 6.7 Chạy Java khi benchmark: `polyglot/bench/start-java.sh`

Build jar `xxxx-start` (JDK 21) và chạy với cờ, không sửa file nguồn:
- `--spring.jackson.serialization.indent-output=false`
- bucket histogram latency khớp app khác: `--management.metrics.distribution.minimum-expected-value.http.server.requests=100us`
  + `maximum-expected-value=1s` (hoặc SLO bucket tương đương), label `lang=java` gắn ở Prometheus relabel.
*(Quyết định của Claude, sau builder check.)*

## 7. Phân công cho subagent (sơ bộ, plan chi tiết sẽ viết sau)

1. **Bộ đo + hạ tầng** (làm trước, vì đặt ra contract): golden JSON, `check.sh`, proc-sampler,
   prometheus.yml, dashboard, jmx tham số hoá, `run-bench.sh`.
2. **Go**, 3. **Rust**, 4. **.NET** — song song sau khi có contract; mỗi app có test cho: L1 hit,
   L2 hit, DB + put cache, null caching 404, TTL đúng, lock acquire/release, contract check pass.
5. **Chạy đo + tổng hợp** `summary.md` và cập nhật README gốc với bảng so sánh.

## 8. Để lại cho builder

- Chọn phiên bản thư viện cụ thể, cấu trúc file trong từng app.
- Cách lấy `now` và format datetime miễn khớp contract.
- Bucket histogram cụ thể, layout panel Grafana.
- Số thread/connection mặc định cho JMeter/wrk (đề xuất bắt đầu như Java: 200 threads, tăng dần).
