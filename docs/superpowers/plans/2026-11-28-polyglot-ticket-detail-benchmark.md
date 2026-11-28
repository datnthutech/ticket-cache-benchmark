# Polyglot Ticket Detail V2 Benchmark Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Viết lại luồng `getTicketDetailByIdV2` bằng Go, Rust, .NET và đo tải tối đa (req/s, p50/p95/p99, CPU, RAM) của cả 4 ngôn ngữ (gồm Java) bằng một bộ đo chung, hiển thị trên Prometheus/Grafana.

**Architecture:** Mỗi ngôn ngữ là 1 app độc lập trong `xxxx.com/polyglot/<lang>/`, cùng API contract và cùng thuật toán 2 tầng cache + lock. Lõi thuật toán viết sau 4 interface (L1, RedisStore, Locker, Repository) để unit test bằng fake; HTTP + metrics là lớp mỏng bên ngoài. Bộ đo chung (`polyglot/bench/`) gồm `proc-sampler` (CPU/RSS theo cổng), `run-bench.sh` (wrk chính + JMeter phụ) và `summary.md`.

**Tech Stack:** Go 1.27 (`net/http`, otter, go-redis, redsync, go-sql-driver/mysql, client_golang) · Rust stable (axum, tokio, moka, fred, sqlx, prometheus) · .NET 10 (Minimal API, MemoryCache, StackExchange.Redis, RedLock.net, MySqlConnector, prometheus-net.AspNetCore) · Java 21 Spring Boot (không sửa code) · wrk, JMeter 5.6, Prometheus, Grafana.

**Spec:** `docs/superpowers/specs/2026-11-28-polyglot-ticket-detail-benchmark-design.md`

Đường dẫn trong plan tính từ `xxxx.com/` trừ khi ghi khác.

## Global Constraints

- Cổng: Java **1122**, Go **1123**, Rust **1124**, .NET **1125**, proc-sampler **9300**.
- Endpoint: `GET /ticket/{ticketId}/detail-v2/{detailId}`; 200 / 404 / 400.
- L1: max **10.000** entry, expireAfterWrite **10s**.
- Redis TTL: data != null → **600s + random[0,59]s**; data == null → **60s**.
- Lock: wait **1s**, lease **5s**; unlock chỉ khi token còn là của mình.
- Redis key app mới: `PRO_TICKET:{lang}:ITEM:{ticketId}:{detailId}`; lock key: `PRO_LOCK:TICKET:{lang}:ITEM:{ticketId}:{detailId}`. `{lang}` ∈ `go|rust|dotnet`.
- Giá trị Redis: JSON `{"data": <TicketDetail|null>, "version": <epochMillis>}`.
- Counter: `ticket_detail_cache_total{source="local|redis|db|db_fallback", lang}`; histogram `http_server_requests_seconds{lang,...}` buckets (giây): `0.0001,0.00025,0.0005,0.001,0.0025,0.005,0.01,0.025,0.05,0.1,0.25,0.5,1`.
- Response: JSON **compact**, `{"code":200,"message":"success","data":{...},"timestamp":"..."}`; 404 message chính xác: `Ticket detail not found: ticketId={t}, detailId={d}`, `data: null`.
- 400 message: `Invalid value for '{ticketId|detailId}': {value}`.
- Datetime: ISO-8601 local không offset (`2026-11-28T10:00:00`), timezone của máy (Asia/Ho_Chi_Minh), khớp Java.
- DB: MySQL `localhost:3316/vetautet` root/root1234, pool max 20; Redis `127.0.0.1:6319`. Override bằng env `DB_DSN`/`REDIS_ADDR`/`PORT`.
- Chỉ log khi xuống DB. Build release (Go build, `cargo build --release`, `dotnet publish -c Release`, không AOT).
- Kịch bản đo: chỉ **tải tối đa**, hot key `/ticket/1/detail-v2/1`. Số chính = **wrk**; JMeter cột riêng.
- Mỗi lần đo chỉ 1 app đang LISTEN trên {1122..1125}.
- Không sửa file nguồn Java.

## Review Focus

1. **Stampede khi L1+L2 trống và 200 request đồng thời** → DB chỉ được gọi đúng 1 lần (test `concurrent_miss_loads_db_once` trong Task 5/6/7).
2. **Lease hết hạn rồi mới unlock** → không được xoá lock của người khác (test `unlock_does_not_release_foreign_lock` trong Task 5/6/7).
3. **Datetime lệch timezone** (driver đọc DATETIME thành UTC) → contract check phát hiện lệch giờ so với Java (Task 1 `check.sh` so `saleStartTime` cùng giá trị với Java cho detail 1, Task 5/6/7 chạy check).
4. **Cache cũ từ app khác/định dạng khác trong Redis** → key có `{lang}` (test `cache_key_includes_lang` trong Task 5/6/7).
5. **Đo nhầm cấu hình** (2 app cùng chạy, hoặc Java còn pretty-print) → `run-bench.sh` dừng với lỗi rõ ràng (test thủ công Task 4 step 3).

---

## Shared test matrix cho lõi thuật toán (dùng ở Task 5, 6, 7)

Mỗi ngôn ngữ viết các test sau trên service lõi với fake L1/Store/Locker/Repo (fake đếm số lần gọi; fake clock nếu cần). Tên test theo convention của ngôn ngữ, giữ nguyên ý nghĩa:

| Test | Setup | Assert |
|---|---|---|
| `l1_hit_skips_redis_and_db` | gọi 2 lần detail (1,1) | lần 2: store.get=1 (chỉ lần 1), repo.calls=1, counter local=1 |
| `l2_hit_fills_l1` | store có sẵn key | trả data, repo.calls=0, counter redis=1, gọi lại → counter local=1 |
| `miss_loads_db_and_puts_cache` | trống | repo.calls=1, counter db=1, store.set TTL ∈ [600s, 659s], L1 có key |
| `not_found_cached_with_60s_ttl` | repo trả null | kết quả null, store.set TTL = 60s, gọi lại → repo.calls vẫn 1 |
| `activity_mismatch_is_not_found` | repo có id=1 activity=2, hỏi ticket 1 | null |
| `lock_timeout_falls_back_to_db` | locker.tryLock=false, store trống | repo.calls=1, counter db_fallback=1, không set cache |
| `double_check_after_lock` | store trống lần get đầu, có data lần get thứ 2 | repo.calls=0 |
| `lock_released_on_db_error` | repo ném lỗi | lỗi lan ra, locker.unlock được gọi 1 lần |
| `cache_key_includes_lang` | — | key = `PRO_TICKET:{lang}:ITEM:1:1`, lock key = `PRO_LOCK:TICKET:{lang}:ITEM:1:1` |
| `concurrent_miss_loads_db_once` | Redis + MySQL thật (integration), xoá key, 200 request song song | repo/DB query count = 1 (đếm qua counter `db`) |
| `unlock_does_not_release_foreign_lock` | Redis thật: lock A lease 100ms, chờ hết hạn, B lấy lock, A unlock | key lock vẫn tồn tại với token của B |

Mapper tests (mỗi ngôn ngữ): status 0/1/2/7 → `INACTIVE/ACTIVE/CLOSED/UNKNOWN`; `soldOut` khi stock 0 và -1; `onSale`: now == start → true, now == end → false, status INACTIVE → false, stock 0 → false.

HTTP tests: `/ticket/abc/detail-v2/1` → 400 đúng message; `/ticket/1/detail-v2/999999` → 404 đúng message; 200 body không chứa `\n`.

---

### Task 0: Toolchain + hạ tầng sẵn sàng

**Files:** không có file mới.

- [ ] **Step 1: Cài toolchain (user đã đồng ý dùng Homebrew)**

Run: `brew install rustup jmeter && rustup-init -y && brew install --cask dotnet-sdk`
Expected: không lỗi.

- [ ] **Step 2: Xác nhận phiên bản**

Run: `cargo --version && dotnet --list-sdks && jmeter --version | head -5 && go version && wrk --version`
Expected: cargo ≥ 1.85, có SDK `10.x`, JMeter 5.6.x. Nếu `dotnet` vẫn trỏ SDK 6 (`~/.dotnet`), ghi chú dùng `/usr/local/share/dotnet/dotnet` và báo lại.

- [ ] **Step 3: Bật hạ tầng**

Run: `docker compose -f environment/docker-compose-dev.yml up -d && sleep 20 && docker exec pre-event-mysql mysql -uroot -proot1234 -e "select count(*) from vetautet.ticket_item"`
Expected: count ≥ 5030.

---

### Task 1: Contract — golden JSON, `check.sh`, `start-java.sh`

**Files:**
- Create: `polyglot/README.md` (cách chạy, bảng cổng)
- Create: `polyglot/bench/start-java.sh`
- Create: `polyglot/contract/golden/detail-1-1.json`, `detail-1-3.json`, `notfound-1-999999.json`, `badrequest.json`
- Create: `polyglot/contract/check.sh`
- Create: `polyglot/contract/check.py` (logic so sánh, chạy bằng `python3 -I`)

**Interfaces:**
- Produces: `polyglot/contract/check.sh <port>` → exit 0 khi khớp, exit 1 + diff khi lệch. Task 4/5/6/7 dùng.
- Produces: `polyglot/bench/start-java.sh` → build jar (`./mvnw -q -pl xxxx-start -am package -DskipTests` hoặc `mvn`), chạy với JDK 21 và cờ:
  `--spring.jackson.serialization.indent-output=false --management.metrics.distribution.minimum-expected-value.http.server.requests=100us --management.metrics.distribution.maximum-expected-value.http.server.requests=1s`. In PID, log ra `polyglot/bench/results/java.log`.

- [ ] **Step 1: Viết `start-java.sh` và chạy Java**

Run: `polyglot/bench/start-java.sh && sleep 15 && curl -s localhost:1122/ticket/1/detail-v2/1`
Expected: 1 dòng JSON compact, `"code":200`. Nếu không có JDK 21: `/usr/libexec/java_home -v 21` rỗng → dừng, báo user (memory: máy có JDK 27).

- [ ] **Step 2: Lưu golden từ Java**

Lấy response của `/ticket/1/detail-v2/1`, `/ticket/1/detail-v2/3` (sold out), `/ticket/1/detail-v2/999999` (404), `/ticket/abc/detail-v2/1` (400) vào các file golden (pretty-print bằng `python3 -m json.tool` để dễ đọc).

- [ ] **Step 3: Viết `check.py <port>`**

Với mỗi golden: gọi app ở `<port>`, so HTTP status; so tập key và kiểu JSON đệ quy; so giá trị mọi field trừ `timestamp`, `onSale`, `saleStartTime`, `saleEndTime`; với 3 field datetime chỉ kiểm regex `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?$`; riêng `saleStartTime` của detail 1-1 so **bằng giá trị với Java đang chạy nếu Java LISTEN**, nếu không thì so với golden (cùng seed docker). Kiểm thêm body không chứa `\n`. 400: chỉ so status, `code`, và `message` bắt đầu bằng `Invalid value for '`.

- [ ] **Step 4: Kiểm check với Java**

Run: `polyglot/contract/check.sh 1122`
Expected: `PASS 4/4`, exit 0. Thử sửa 1 giá trị golden → FAIL có diff → hoàn tác.

- [ ] **Step 5: Commit**

```bash
git add polyglot/README.md polyglot/contract polyglot/bench/start-java.sh
git commit -m "polyglot: add API contract check and Java benchmark launcher"
```

---

### Task 2: `proc-sampler`

**Files:**
- Create: `polyglot/bench/proc-sampler/go.mod`, `main.go`, `sampler.go`, `sampler_test.go`

**Interfaces:**
- Produces: binary `polyglot/bench/proc-sampler/proc-sampler` lắng nghe `:9300/metrics`, gauges `bench_process_cpu_percent{lang}`, `bench_process_rss_bytes{lang}`, `bench_process_threads{lang}`; map cổng→lang cố định 1122 java, 1123 go, 1124 rust, 1125 dotnet. Sample mỗi 1s.
- Produces: `GET :9300/sample?lang=<lang>` → JSON `{"cpu":<float>,"rss":<int>}` (giá trị hiện tại) để `run-bench.sh` đọc mà không cần Prometheus.

- [ ] **Step 1: Test thất bại**

`TestParsePs`: `parsePs("  152.3  48212  37\n")` → `cpu=152.3, rssBytes=48212*1024, threads=37`.
`TestFindListenPid`: chạy `net.Listen("tcp", ":0")` trong test, `findListenPid(port)` trả `os.Getpid()`.
`TestMetricsOmitsDeadPort`: với port không có process → `/metrics` không chứa `lang="rust"`.

- [ ] **Step 2: Run** `cd polyglot/bench/proc-sampler && go test ./...` → FAIL (undefined).

- [ ] **Step 3: Implement** `parsePs(out string) (cpu float64, rssBytes int64, threads int, err error)`, `findListenPid(port int) (int, error)` (lsof `-nP -iTCP:<port> -sTCP:LISTEN -t`), `sampleOnce(pid int)` dùng `ps -o %cpu=,rss= -p <pid>` và số thread bằng `ps -M -p <pid> | tail -n +2 | wc -l`. Dùng client_golang `GaugeVec`, xoá label khi process biến mất.

- [ ] **Step 4: Run** `go test ./... && go build -o proc-sampler .` → PASS; chạy với Java bật: `curl -s localhost:9300/metrics | grep 'lang="java"'` có 3 dòng.

- [ ] **Step 5: Commit** `git add polyglot/bench/proc-sampler && git commit -m "polyglot: add proc-sampler for per-port CPU/RSS"` (gitignore binary `proc-sampler`).

---

### Task 3: Prometheus, Grafana, JMeter tham số hoá

**Files:**
- Modify: `environment/prometheus/prometheus.yml` (thêm `lang: java` label cho job `banvetau-springboot`; thêm jobs `polyglot-go` :1123, `polyglot-rust` :1124, `polyglot-dotnet` :1125 path `/metrics` scrape 5s label `lang`; job `proc-sampler` `host.docker.internal:9300` scrape 2s)
- Create: `environment/grafana/dashboards/polyglot-compare.json`
- Modify: `jmeter/test-plans/ticket-detail.jmx` (path thành `/ticket/${TICKET_ID}/${__P(endpoint,detail)}/${DETAIL_ID}`; default giữ `detail` để `run-jmeter.sh` cũ không đổi hành vi)

**Interfaces:**
- Produces: JMeter property `-Jendpoint=detail-v2 -Jport=<port>`.
- Produces: dashboard uid `polyglot-compare`, biến `lang` (multi, giá trị từ `label_values(bench_process_rss_bytes, lang)` ∪ `ticket_detail_cache_total`). Panel: req/s `sum by(lang)(rate(http_server_requests_seconds_count{uri=~".*detail-v2.*"}[30s]))`, p50/p95/p99 `histogram_quantile`, error rate (status != 200), CPU% (`bench_process_cpu_percent`), RSS, cache source rate.

- [ ] **Step 1: Sửa prometheus.yml, reload**

Run: `docker restart pre-event-prometheus && sleep 5 && curl -s localhost:9090/api/v1/targets | python3 -c "import sys,json;print(sorted({t['labels'].get('lang') for t in json.load(sys.stdin)['data']['activeTargets']}))"`
Expected: chứa `'java','go','rust','dotnet'` (target down là bình thường khi app tắt).

Lưu ý: label `uri` khác nhau giữa runtime — mỗi app mới phải dùng label `uri="/ticket/{ticketId}/detail-v2/{detailId}"` (template, không phải path thật) giống Micrometer. Ghi rõ trong Task 5/6/7.

- [ ] **Step 2: Dashboard** — tạo JSON, `docker restart pre-event-grafana`, mở `localhost:3000/d/polyglot-compare` thấy panel Java có dữ liệu khi chạy `wrk -t4 -c50 -d20s http://localhost:1122/ticket/1/detail-v2/1`.

- [ ] **Step 3: JMeter** — Run: `jmeter -n -t jmeter/test-plans/ticket-detail.jmx -Jport=1122 -Jendpoint=detail-v2 -Jthreads=10 -Jduration=10 -l /tmp/x.jtl` (dùng scratchpad) → error % = 0, sampler URL có `detail-v2`.

- [ ] **Step 4: Commit** `git commit -m "polyglot: Prometheus jobs, Grafana compare dashboard, parametrize JMeter endpoint"`

---

### Task 4: `run-bench.sh` + `summary.md`

**Files:**
- Create: `polyglot/bench/run-bench.sh`, `polyglot/bench/summary.md` (header bảng), `polyglot/bench/lib/parse_wrk.py`, `polyglot/bench/lib/parse_jtl.py`, `polyglot/bench/lib/test_parsers.py`, `polyglot/bench/results/.gitkeep`
- Modify: `.gitignore` (thêm `polyglot/bench/results/*/` trừ `*.txt`, binary Rust/Go/.NET build outputs)

**Interfaces:**
- Consumes: `check.sh <port>` (Task 1), `:9300/sample?lang=` (Task 2), `-Jendpoint/-Jport` (Task 3).
- Produces: `run-bench.sh <java|go|rust|dotnet>`, env `CONNS` (default 200), `THREADS` (wrk, default 4), `DURATION` (default 60s), `WARMUP` (default 30s), `JMETER_THREADS` (default = CONNS). Dòng `summary.md`:
  `| <ISO time> | <lang> | <conns> | wrk req/s | p50 | p95 | p99 | err% | JMeter req/s | JMeter p95 | CPU avg% | CPU max% | RSS max MB |`

- [ ] **Step 1: Test parser thất bại** — `test_parsers.py`: với output wrk mẫu (lấy từ `jmeter/wrk/report.lua` format, có `Requests/sec: 30718.12` và `50% 0.30ms`, `99% 6.04ms`) → `parse_wrk` trả `{"rps":30718.12,"p50_ms":0.30,"p99_ms":6.04,...}`; với `.jtl` CSV 4 dòng mẫu → `parse_jtl` trả rps, p95, error%. Run `python3 -I polyglot/bench/lib/test_parsers.py` → FAIL.

- [ ] **Step 2: Implement parsers**, run lại → PASS.

- [ ] **Step 3: Implement `run-bench.sh`** theo trình tự spec §6.6: map cổng → kiểm tra chỉ đúng 1 cổng trong {1122..1125} đang LISTEN (cổng của lang), sai thì `exit 2` với message liệt kê cổng; `check.sh` (đã gồm kiểm không có `\n`); `ulimit -n 65536`; warm-up wrk `WARMUP`; chạy wrk `--latency` trong khi vòng lặp nền đọc `/sample` mỗi 1s vào file; chạy JMeter non-GUI cùng URL; tính CPU avg/max, RSS max; append `summary.md`; cảnh báo nếu wrk rps > JMeter rps × 1.2. Lưu raw vào `results/<lang>-<YYYYmmdd-HHMMSS>/`.

Kiểm thủ công: (a) Java chạy bình thường không qua `start-java.sh` (pretty) → exit ≠ 0 với lỗi contract; (b) bật thêm `python3 -m http.server 1123` → exit 2; (c) `DURATION=10s WARMUP=5s run-bench.sh java` → 1 dòng mới trong `summary.md`, đủ cột.

- [ ] **Step 4: Commit** `git commit -m "polyglot: run-bench script and summary table"`

---

### Task 5: App Go (cổng 1123) — chạy song song với Task 6, 7 sau Task 1

**Files:**
- Create: `polyglot/go/go.mod` (module `ticketbench`), `cmd/server/main.go`, `internal/ticket/model.go` (TicketDetail, DTO, mapper), `internal/ticket/service.go` (thuật toán), `internal/ticket/ports.go` (interfaces), `internal/ticket/service_test.go`, `internal/ticket/mapper_test.go`, `internal/infra/{l1.go,redis.go,lock.go,mysql.go}`, `internal/infra/integration_test.go` (build tag `integration`), `internal/httpapi/{handler.go,metrics.go,handler_test.go}`

**Interfaces:**
- Produces (internal): `type Service struct{...}`; `func (s *Service) GetDetail(ctx context.Context, ticketID, detailID int64) (*TicketDetail, error)` (nil,nil = not found). Ports: `L1{Get(key) (*CacheValue, bool); Put(key, *CacheValue)}`, `Store{Get(ctx,key) (*CacheValue, error); Set(ctx,key,*CacheValue, ttl time.Duration) error}`, `Locker{TryLock(ctx,key, wait, lease time.Duration) (Unlock func() error, ok bool, err error)}`, `Repo{FindByID(ctx,id int64) (*TicketDetail, error)}`, `Counter{Inc(source string)}`. `CacheValue{Data *TicketDetail \`json:"data"\`; Version int64 \`json:"version"\`}`.
- Consumes: `check.sh 1123` (Task 1).

- [ ] **Step 1: Mapper + service tests** theo Shared test matrix (trừ 2 test integration) và mapper tests. `go test ./internal/ticket/...` → FAIL.
- [ ] **Step 2: Implement model/mapper/service** theo spec §5; jitter `rand.IntN(60)`. → PASS.
- [ ] **Step 3: Infra + integration tests** — L1 = otter (capacity 10000, `WithTTL(10s)`), Store = go-redis `GET`/`SET EX`, Locker = redsync (`WithExpiry(5s)`, retry đến hết 1s), Repo = `database/sql` `SELECT id,name,description,stock_initial,stock_available,is_stock_prepared,price_original,price_flash,sale_start_time,sale_end_time,status,activity_id FROM ticket_item WHERE id=?`, DSN có `parseTime=true&loc=Local`, `SetMaxOpenConns(20)`. Run `go test -tags integration ./internal/infra/...` (cần docker) → `concurrent_miss_loads_db_once`, `unlock_does_not_release_foreign_lock` PASS.
- [ ] **Step 4: HTTP + metrics** — `http.ServeMux` pattern `GET /ticket/{ticketId}/detail-v2/{detailId}`, `encoding/json` compact; `/metrics` promhttp; middleware histogram `http_server_requests_seconds{method,uri,status,lang="go"}` với uri template cố định và buckets ở Global Constraints; counter `ticket_detail_cache_total{source,lang="go"}`. HTTP tests (400/404/no newline) PASS.
- [ ] **Step 5: Build + contract** — `go build -o bin/server ./cmd/server && PORT=1123 ./bin/server &` rồi `polyglot/contract/check.sh 1123` → `PASS 4/4`; `curl -s localhost:1123/metrics | grep 'lang="go"'` có counter + histogram. Tắt app.
- [ ] **Step 6: Commit** `git commit -m "polyglot: Go implementation of ticket detail V2"`

---

### Task 6: App Rust (cổng 1124)

**Files:**
- Create: `polyglot/rust/Cargo.toml` (crate `ticketbench`, `[profile.release] lto="thin"`, `codegen-units=1`), `src/main.rs`, `src/model.rs` (+ `#[cfg(test)]` mapper tests), `src/ports.rs`, `src/service.rs` (+ unit tests với fakes), `src/infra/{mod.rs,l1.rs,redis.rs,lock.rs,mysql.rs}`, `src/http.rs`, `src/metrics.rs`, `tests/integration.rs` (`#[ignore]`, chạy với `--ignored`), `tests/http.rs`

**Interfaces:**
- Produces: `pub struct Service<L: L1, S: Store, K: Locker, R: Repo>`; `pub async fn get_detail(&self, ticket_id: i64, detail_id: i64) -> anyhow::Result<Option<TicketDetail>>`. Trait methods tương đương Task 5 (async, `Locker::try_lock(&self, key, wait, lease) -> Result<Option<LockGuard>>`, `LockGuard::unlock(self) -> Result<()>`). `CacheValue { data: Option<TicketDetail>, version: i64 }` serde.
- Datetime: `chrono::NaiveDateTime`, serialize `%Y-%m-%dT%H:%M:%S`; `timestamp` dùng `Local::now().naive_local()`.

- [ ] **Step 1: Tests** (matrix + mapper) — `cargo test` → FAIL.
- [ ] **Step 2: Implement model/service** → `cargo test` PASS.
- [ ] **Step 3: Infra** — moka `future::Cache` (max 10000, `time_to_live(10s)`), fred pool (size 8), lock: `SET key token NX PX 5000`, retry mỗi 10ms đến 1s; unlock Lua `if redis.call('get',KEYS[1])==ARGV[1] then return redis.call('del',KEYS[1]) else return 0 end`; sqlx MySqlPool max 20 (sqlx đọc DATETIME thành NaiveDateTime, không đổi tz). `cargo test -- --ignored` (cần docker) → 2 integration tests PASS.
- [ ] **Step 4: HTTP + metrics** — axum `Router` route `/ticket/{ticket_id}/detail-v2/{detail_id}`; path không phải số → custom rejection trả 400 đúng message (không dùng message mặc định của axum); tokio multi-thread mặc định; histogram/counter label `lang="rust"`, uri template. `cargo test --test http` PASS.
- [ ] **Step 5: Build + contract** — `cargo build --release && PORT=1124 ./target/release/ticketbench &` → `check.sh 1124` PASS 4/4. Tắt app.
- [ ] **Step 6: Commit** `git commit -m "polyglot: Rust implementation of ticket detail V2"` (gitignore `target/`).

---

### Task 7: App .NET (cổng 1125)

**Files:**
- Create: `polyglot/dotnet/TicketBench.sln`, `src/TicketBench/TicketBench.csproj` (net10.0, `<InvariantGlobalization>true</InvariantGlobalization>`, `<ServerGarbageCollector>true</ServerGarbageCollector>`), `Program.cs`, `Model/TicketDetail.cs`, `Model/TicketMapper.cs`, `Core/Ports.cs`, `Core/TicketDetailService.cs`, `Infra/{L1MemoryCache.cs,RedisStore.cs,RedLocker.cs,MySqlRepo.cs}`, `Http/Endpoints.cs`, `Http/Metrics.cs`; `tests/TicketBench.Tests/TicketBench.Tests.csproj` (xUnit), `ServiceTests.cs`, `MapperTests.cs`, `HttpTests.cs` (WebApplicationFactory), `IntegrationTests.cs` (`[Trait("Category","Integration")]`)

**Interfaces:**
- Produces: `public sealed class TicketDetailService { Task<TicketDetail?> GetDetailAsync(long ticketId, long detailId, CancellationToken ct) }`; interfaces `IL1Cache`, `ICacheStore`, `ILocker` (`Task<IAsyncDisposable?> TryLockAsync(string key, TimeSpan wait, TimeSpan lease)`), `ITicketRepo`, `ICacheCounter`. `record CacheValue(TicketDetail? Data, long Version)`.
- JSON: `System.Text.Json` source-generated context, camelCase, compact, datetime converter `yyyy-MM-ddTHH:mm:ss` (giây lẻ cho `timestamp`). Tắt logging request mặc định (`Logging:LogLevel:Microsoft.AspNetCore=Warning`).

- [ ] **Step 1: Tests** (matrix + mapper + HTTP) — `dotnet test --filter Category!=Integration` → FAIL.
- [ ] **Step 2: Implement Model/Core** → PASS.
- [ ] **Step 3: Infra** — `MemoryCache` (`SizeLimit=10000`, mỗi entry Size=1, `AbsoluteExpirationRelativeToNow=10s`), StackExchange.Redis 1 `ConnectionMultiplexer` singleton, RedLock.net `CreateLockAsync(key, expiry 5s, wait 1s, retry 10ms)`, MySqlConnector `MaximumPoolSize=20` (Dapper được phép). `dotnet test --filter Category=Integration` → PASS.
- [ ] **Step 4: HTTP + metrics** — Minimal API `MapGet("/ticket/{ticketId}/detail-v2/{detailId}", ...)` nhận `string` rồi tự `long.TryParse` để trả 400 đúng message; prometheus-net `UseHttpMetrics` **không dùng** (bucket/label khác) — tự viết middleware histogram với buckets + label `lang="dotnet"`, uri template; `/metrics` qua `MapMetrics()`. HTTP tests PASS.
- [ ] **Step 5: Build + contract** — `dotnet publish src/TicketBench -c Release -o out && ASPNETCORE_URLS=http://0.0.0.0:1125 dotnet out/TicketBench.dll &` → `check.sh 1125` PASS 4/4. Tắt app.
- [ ] **Step 6: Commit** `git commit -m "polyglot: .NET implementation of ticket detail V2"` (gitignore `bin/ obj/ out/`).

---

### Task 8: Chạy benchmark + tổng hợp

**Files:**
- Modify: `polyglot/bench/summary.md`, `polyglot/README.md` (cách chạy từng app), `README.md` gốc repo (thêm mục "Polyglot comparison" với bảng median)
- Create: `polyglot/bench/results/*.txt` (output wrk text)

- [ ] **Step 1: Tìm mức connection cho tải tối đa** — với Java và Go: `CONNS` = 50, 200, 500, 1000 (`DURATION=30s`), chọn mức mà req/s không tăng thêm > 5%; dùng chung mức đó cho cả 4 ngôn ngữ. Ghi lựa chọn vào `summary.md`.
- [ ] **Step 2: Đo** — mỗi ngôn ngữ, lần lượt (chỉ 1 app bật, có `proc-sampler` chạy, `DURATION=60s`): 3 lần `run-bench.sh <lang>`. Java bật bằng `start-java.sh`. Giữa các ngôn ngữ chờ 30s cho máy nguội.
- [ ] **Step 3: Kiểm tính đúng** — sau mỗi ngôn ngữ, Grafana/`/metrics` có `ticket_detail_cache_total{source="db"}` ≤ 1 trong lượt đo (hot key không xuống DB), error% = 0. Ghi lại cảnh báo JMeter nếu có.
- [ ] **Step 4: Tổng hợp** — bảng median của 3 lần cho mỗi ngôn ngữ (wrk req/s, p50/p95/p99, CPU avg, RSS max, JMeter req/s) vào `summary.md` và README gốc, kèm ghi chú phương pháp: máy, cùng host với load generator, hot key, mức connection.
- [ ] **Step 5: Commit** `git commit -m "polyglot: benchmark results for Java, Go, Rust, .NET"`

---

## Thứ tự & song song

```
Task 0 → Task 1 ─┬→ Task 2 → Task 3 → Task 4 ─┐
                 ├→ Task 5 (Go)               ├→ Task 8
                 ├→ Task 6 (Rust)             │
                 └→ Task 7 (.NET) ────────────┘
```
Task 5/6/7 chỉ cần contract (Task 1) và docker; không phụ thuộc lẫn nhau hay Task 2–4 → giao 3 subagent song song. Task 8 do session chính chạy (cần máy rảnh, tuần tự).
