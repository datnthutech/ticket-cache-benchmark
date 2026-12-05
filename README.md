# ticket-cache-benchmark

A train-ticket backend (Spring Boot 3, DDD modules) where I measured how far a read-heavy endpoint, `GET /ticket/{id}/detail/{detailId}`, can go before and after adding a two-level cache with a distributed lock.

> **Context:** a personal, course-based learning project. The DDD skeleton follows a Vietnamese backend course (TipsJavascript). The ticket-detail caching versions (V2, V3), the stampede protection, the monitoring stack and all load tests are my own work.

## Result: same endpoint, same machine, 2,000 requests per second for 30 s

| | V1: read straight from MySQL | V2: Caffeine + Redis + Redisson lock |
|---|---|---|
| Success rate | 83.72% (9,767 connection resets) | **100%** |
| Real throughput | 885 req/s | **2,000 req/s** |
| p50 latency | 4.78 s | **0.30 ms** |
| p95 latency | 5.69 s | **1.27 ms** |
| p99 latency | 5.92 s | **6.04 ms** |

Measured with [vegeta](https://github.com/tsenart/vegeta) on an Apple M1 Pro (8 cores, 16 GB), with the app, MySQL and Redis on the same laptop. Raw reports are in [`xxxx.com/benchmark/`](xxxx.com/benchmark/). These are local numbers for a single hot key, not production figures.

**Why V1 falls over:** each request takes a Tomcat thread (200 max) and a Hikari connection (pool of 20). At 2,000 req/s the requests queue on the DB pool, the accept backlog overflows and the OS starts resetting connections.

## How V2 reads a ticket detail

```
request
  └─ L1  Caffeine (in-process, 10,000 entries, 10 s TTL)    hit → return
  └─ L2  Redis    (10 min TTL + 0–60 s random jitter)       hit → fill L1, return
  └─ miss → Redisson lock "PRO_LOCK:TICKET:ITEM:{id}" (wait 1 s, lease 5 s)
        ├─ got the lock → check Redis again → load MySQL → write L2 + L1 → unlock
        └─ no lock      → re-read the cache, fall back to MySQL if still empty
```

| Problem | What the code does |
|---|---|
| Cache stampede (many misses on one hot key at once) | Only the lock holder loads from MySQL; others wait up to 1 s and re-read the cache. Double-check after acquiring the lock |
| Lock held forever if the instance dies | 5 s lease time, and unlock only if `isHeldByCurrentThread()` |
| Cache penetration (requests for ids that do not exist) | Cache the "not found" result for 60 s |
| Cache avalanche (many keys expiring together) | Random 0–60 s added to every Redis TTL |
| Visibility | Micrometer counter `ticket.detail.cache{source=local\|redis\|db\|db_fallback}`, scraped by Prometheus, shown in Grafana |

The main logic is in [`TicketDetailAppServiceImpl.java`](xxxx.com/xxxx-application/src/main/java/com/xxxx/ddd/application/service/ticket/impl/TicketDetailAppServiceImpl.java).

## Endpoints (port 1122)

| Endpoint | Version |
|---|---|
| `GET /ticket/{ticketId}/detail/{detailId}` | V1, MySQL only |
| `GET /ticket/{ticketId}/detail-v2/{detailId}` | V2, two-level cache + lock |
| `GET /ticket/{ticketId}/detail-v3/{detailId}` | V3, same as V2 but the local-cache hit path reuses one metric counter instead of looking it up per request |

## Stack

Java 21, Spring Boot 3.5, Spring Data JPA, MySQL 8, Redis, Redisson, Caffeine, Resilience4j, Micrometer, Prometheus, Grafana, Docker Compose, vegeta, wrk, JMeter.

## Modules

| Module | Role |
|---|---|
| `xxxx-controller` | REST controllers, exception handler |
| `xxxx-application` | Use cases, DTOs, the caching logic |
| `xxxx-domain` | Entities, repository interfaces, domain services |
| `xxxx-infrastructure` | JPA, Redis, Redisson lock, config |
| `xxxx-start` | Spring Boot entry point, `application.yml` |

## Run it locally

Requires JDK 21 and Docker.

```bash
cd xxxx.com
docker compose -f environment/docker-compose-dev.yml up -d
# MySQL :3316, Redis :6319, Prometheus :9090, Grafana :3000
# run com.xxxx.StartApplication from the IDE (module xxxx-start)
curl http://localhost:1122/ticket/1/detail-v2/1
```

The passwords in `docker-compose-dev.yml` and `application.yml` are for the local Docker setup only.

## Load test

```bash
echo "GET http://localhost:1122/ticket/1/detail-v2/1" \
  | vegeta attack -rate=2000 -duration=30s | vegeta report
```

wrk and JMeter scripts are in [`xxxx.com/jmeter/`](xxxx.com/jmeter/). Turn off `spring.jpa.show-sql` before load testing.

## Polyglot comparison: same V2 flow in Go, Rust and .NET

The V2 flow was rewritten in Go, Rust and .NET with the same algorithm: L1 10 s, Redis 10 min + jitter, lock wait 1 s / lease 5 s, double-check, null caching. Every rewrite returns the same JSON as Java and has to pass a [contract check](xxxx.com/polyglot/contract/) before it is measured.

### Results (re-run on 2026-12-05, median of 3 runs)

| | wrk req/s | vs Java | p50 | p95 | p99 | CPU avg | req/s per core | RSS max | JMeter req/s |
|---|---|---|---|---|---|---|---|---|---|
| **Rust** 1.100 (axum/tokio, moka) | **65,607** | 1.70× | 2.99 ms | 3.34 ms | 3.56 ms | 206% | 31,910 | 33 MB | 57,531 |
| .NET 11 (Minimal API/Kestrel, MemoryCache) | 61,235 | 1.59× | 3.20 ms | 3.65 ms | 4.49 ms | 372% | 16,457 | 174 MB | 54,830 |
| Go 1.27 (net/http, otter) | 52,896 | 1.37× | 3.74 ms | 4.09 ms | 4.85 ms | 310% | 17,085 | 45 MB | 56,679 |
| Java 21 (Spring MVC/Tomcat, Caffeine) | 38,620 | 1.00× | 5.06 ms | 5.70 ms | 7.92 ms | 383% | 10,083 | 746 MB | 41,765 |

CPU 100% means one busy core; the machine has 8.

### How it was measured

| | |
|---|---|
| Machine | MacBook Pro 14-inch, 2021 (`MacBookPro18,3`) |
| Chip / RAM | Apple M1 Pro, 8 cores (6 performance + 2 efficiency), 16 GB |
| OS | macOS Golden Gate 27.0.1 |
| Runtimes | JDK 21.0.8 (Corretto), Go 1.27.1, Rust 1.100.1, .NET SDK 11.0.100 |
| Tools | wrk 4.2.0, JMeter 5.6.3, Docker 29.7.2 (VM with 8 CPUs, about 2 GB RAM) |
| Layout | the apps run natively on macOS; MySQL, Redis, Prometheus and Grafana run in Docker; the load generator is on the same laptop |
| Request | `GET /ticket/1/detail-v2/1`, one hot key |
| Load | max load, 200 connections: wrk (`-t4 -c200`), then JMeter (200 threads, 5 s ramp-up) |
| Duration | 30 s warm-up (not counted), 60 s measured, 3 runs per language, one app running at a time |
| CPU / RAM | sampled every second during the wrk run by [`proc-sampler`](xxxx.com/polyglot/bench/proc-sampler/) |
| Quality | 0% errors in all 12 runs (wrk and JMeter); wrk req/s of the 3 runs differed by at most 1.3% per language |

### What the numbers say

- **Rust has the highest throughput and the lowest p99.** It is about 7% ahead of .NET and does nearly twice the requests per core of .NET or Go.
- **.NET versus Go:** .NET serves about 16% more requests, while Go uses less CPU and about a quarter of the memory. Per core they are close.
- **Java has the lowest throughput and the highest memory use** in this setup.
- **The ranking repeats.** wrk req/s is within 2.2% of the first measurement on 2026-11-28 for all four languages.

### Read them with these limits

- This measures the **L1 cache-hit path**. Each app went to MySQL only 5 times over its 3 runs, so it says nothing about database performance.
- The load generator shares the CPU with the apps. Rust used only about 2 of 8 cores, so its real ceiling is probably higher. Per-core throughput is the fairer comparison.
- **Memory is not stable between sessions:** Java's peak RSS was 457 MB and .NET's 92 MB on 2026-11-28, against 746 MB and 174 MB here. The cause was not investigated.
- Rank by the wrk column. Against wrk, JMeter read about 7–8% higher for Java and Go and about 11–12% lower for Rust and .NET in this run.
- A first attempt on 2026-12-05, with other desktop apps open, varied by up to 19% between runs and put .NET above Rust. It was discarded. Close heavy apps before measuring.

### Reproduce

Build the apps first (see the [benchmark guide](xxxx.com/BENCHMARK_GUIDE.md), in Vietnamese), then from `xxxx.com/`, using Go as the example:

```bash
docker compose -p environment -f environment/docker-compose-dev.yml up -d
(cd polyglot/bench/proc-sampler && ./proc-sampler)   # terminal 1: CPU/RAM sampler
(cd polyglot/go && ./bin/server)                     # terminal 2: the app, port 1123
polyglot/bench/run-bench.sh go                       # terminal 3: warm-up, wrk, JMeter
```

Raw rows for every run: [`xxxx.com/polyglot/bench/summary.md`](xxxx.com/polyglot/bench/summary.md). App layout and contract check: [`xxxx.com/polyglot/README.md`](xxxx.com/polyglot/README.md).

## Next steps

- Repeat the test with many keys (realistic hit ratio) instead of one hot key
- Run the load generator on a separate machine
- Write path: decrement stock with a Lua script in Redis, then persist asynchronously
