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

## Next steps

- Repeat the test with many keys (realistic hit ratio) instead of one hot key
- Run the load generator on a separate machine
- Write path: decrement stock with a Lua script in Redis, then persist asynchronously
