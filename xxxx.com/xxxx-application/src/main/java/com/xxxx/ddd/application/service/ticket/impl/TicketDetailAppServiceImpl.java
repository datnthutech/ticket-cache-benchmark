package com.xxxx.ddd.application.service.ticket.impl;

import com.xxxx.ddd.application.model.TicketDTO;
import com.xxxx.ddd.application.model.TicketDetailDTO;
import com.github.benmanes.caffeine.cache.Cache;
import com.github.benmanes.caffeine.cache.Caffeine;
import com.xxxx.ddd.application.model.cache.TicketDetailCache;
import com.xxxx.ddd.application.model.mapper.TicketMapper;
import com.xxxx.ddd.application.service.ticket.TicketDetailAppService;
import com.xxxx.ddd.domain.exception.TicketNotFoundException;
import com.xxxx.ddd.domain.model.entity.Ticket;
import com.xxxx.ddd.domain.model.entity.TicketDetail;
import com.xxxx.ddd.domain.model.enums.TicketStatus;
import com.xxxx.ddd.domain.service.TicketDetailDomainService;
import com.xxxx.ddd.domain.service.TicketDomainService;
import com.xxxx.ddd.infrastructure.cache.redis.RedisInfrasService;
import com.xxxx.ddd.infrastructure.distributed.redisson.RedisDistributedLocker;
import com.xxxx.ddd.infrastructure.distributed.redisson.RedisDistributedService;
import io.micrometer.core.instrument.Counter;
import io.micrometer.core.instrument.MeterRegistry;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;

import java.time.Duration;
import java.util.List;
import java.util.concurrent.ThreadLocalRandom;
import java.util.concurrent.TimeUnit;

/**
 * Service xử lý chính của Ticket.
 * Hiện tại: đọc THẲNG MySQL (Controller -> AppService -> DomainService -> Repository -> JPA -> MySQL).
 * TODO: thay bằng cơ chế mới (local cache / Redis distributed cache / lock ...)
 */
@Slf4j
@Service
@RequiredArgsConstructor
public class TicketDetailAppServiceImpl implements TicketDetailAppService {

    private static final int MAX_PAGE_SIZE = 100;

    private final TicketDomainService ticketDomainService;
    private final TicketDetailDomainService ticketDetailDomainService;

    @Override
    public List<TicketDTO> getTickets(Integer status, int page, int size) {
        int safePage = Math.max(page, 0);
        int safeSize = Math.min(Math.max(size, 1), MAX_PAGE_SIZE);
        TicketStatus ticketStatus = (status == null) ? null : TicketStatus.fromCode(status);

        return ticketDomainService.getTickets(ticketStatus, safePage, safeSize).stream()
                .map(ticket -> TicketMapper.toDTO(ticket, null))
                .toList();
    }

    @Override
    public TicketDTO getTicketById(Long ticketId) {
        log.info("Get ticket from DB: ticketId={}", ticketId);
        Ticket ticket = ticketDomainService.getTicketById(ticketId);
        List<TicketDetail> details = ticketDetailDomainService.getTicketDetailsByTicketId(ticketId);
        return TicketMapper.toDTO(ticket, details);
    }

    @Override
    public TicketDetailDTO getTicketDetailById(Long ticketId, Long detailId) {
        // Max: 1950 req/s
        log.info("Get ticket detail from DB: ticketId={}, detailId={}", ticketId, detailId);
        TicketDetail detail = ticketDetailDomainService.getTicketDetailById(ticketId, detailId);
        return TicketMapper.toDTO(detail);
    }

    @Override
    public TicketDetailDTO getTicketDetailByIdV2(Long ticketId, Long detailId) {
        // Max: 30718.12 req/s  (đo lại bằng vegeta với /ticket/{ticketId}/detail-v2/{detailId})
        // 3687267 requests in 2.00m, 2.28GB read
        return toResponse(getTicketDetailWithCache(ticketId, detailId), ticketId, detailId);
    }

    /**
     * V3 = V2 + hot path tối ưu (profile JFR: logic cache chỉ ~1% CPU, nên phần lợi chủ yếu ở runtime config).
     *  - Hit local cache: trả luôn, không đi qua getTicketDetailWithCache.
     *  - Counter tạo sẵn 1 lần (V2 gọi meterRegistry.counter(...) mỗi request -> build Meter.Id + tra map).
     *  - Miss local: dùng lại nguyên luồng V2 (Redis -> lock -> double-check -> DB -> put cache).
     */
    @Override
    public TicketDetailDTO getTicketDetailByIdV3(Long ticketId, Long detailId) {
        // Max: ? req/s  (đo bằng vegeta với /ticket/{ticketId}/detail-v3/{detailId})
        TicketDetailCache local = localCache.getIfPresent(CACHE_KEY_PREFIX + ticketId + ":" + detailId);
        if (local != null) {
            localHitCounter().increment();
            return toResponse(local.data(), ticketId, detailId);
        }
        return toResponse(getTicketDetailWithCache(ticketId, detailId), ticketId, detailId);
    }

    private volatile Counter localHitCounter;

    private Counter localHitCounter() {
        Counter c = localHitCounter;
        if (c == null) {
            // cùng name + tag với V2 -> chung 1 series ticket_detail_cache_total{source="local"}
            c = meterRegistry.counter("ticket.detail.cache", "source", "local");
            localHitCounter = c;
        }
        return c;
    }

    // =====================================================================
    // V2: Local cache (Caffeine) -> Distributed cache (Redis) -> Lock -> DB
    // =====================================================================

    private static final String CACHE_KEY_PREFIX = "PRO_TICKET:ITEM:";
    private static final String LOCK_KEY_PREFIX = "PRO_LOCK:TICKET:ITEM:";

    private static final Duration LOCAL_CACHE_TTL = Duration.ofSeconds(10);   // ngắn: giảm dữ liệu cũ giữa nhiều instance
    private static final Duration REDIS_TTL = Duration.ofMinutes(10);
    private static final Duration REDIS_NULL_TTL = Duration.ofSeconds(60);    // cache null ngắn hơn, tránh "kẹt" null lâu
    private static final long LOCK_WAIT_SECONDS = 1;
    private static final long LOCK_LEASE_SECONDS = 5;                         // lock tự nhả nếu instance chết

    private final RedisInfrasService redisInfrasService;
    private final RedisDistributedService redisDistributedService;
    private final MeterRegistry meterRegistry;

    /** Local cache (L1) trong JVM - mỗi instance 1 bản riêng. */
    private final Cache<String, TicketDetailCache> localCache = Caffeine.newBuilder()
            .maximumSize(10_000)
            .expireAfterWrite(LOCAL_CACHE_TTL)
            .build();

    private TicketDetail getTicketDetailWithCache(Long ticketId, Long detailId) {
        String cacheKey = CACHE_KEY_PREFIX + ticketId + ":" + detailId;

        // 1. Get ticket detail from cache (local -> Redis)
        TicketDetailCache cached = getFromCache(cacheKey);
        // 2. Check data from cache != null then return (kể cả khi data bên trong là null đã được cache)
        if (cached != null) {
            return cached.data();
        }

        // 3. Use DistributedLock to lock: chỉ 1 request (trên toàn bộ instance) được xuống DB cho key này
        RedisDistributedLocker locker = redisDistributedService.getDistributedLock(LOCK_KEY_PREFIX + ticketId + ":" + detailId);
        try {
            boolean isLocked = locker.tryLock(LOCK_WAIT_SECONDS, LOCK_LEASE_SECONDS, TimeUnit.SECONDS);
            if (!isLocked) {
                // Chờ quá lâu mà không lấy được lock: thử cache lần cuối, vẫn miss thì đọc thẳng DB (degrade)
                log.warn("Cannot acquire lock, fallback DB: key={}", cacheKey);
                TicketDetailCache retry = getFromCache(cacheKey);
                return retry != null ? retry.data() : loadFromDb(ticketId, detailId, "db_fallback");
            }

            // 4. Get ticket detail from cache AGAIN (double-check):
            //    trong lúc chờ lock, request giữ lock trước đó có thể đã nạp cache xong
            cached = getFromCache(cacheKey);
            // 5. Check data from cache != null then return
            if (cached != null) {
                return cached.data();
            }

            // 6. Get ticket detail from DB
            TicketDetail detail = loadFromDb(ticketId, detailId, "db");

            // 7. Put ticket detail to cache for both case null or not null (chống cache penetration)
            putToCache(cacheKey, TicketDetailCache.of(detail));

            // 8. Return data
            return detail;
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException("Interrupted while waiting for lock: " + cacheKey, e);
        } finally {
            // 9. Luôn unlock trong finally (kể cả khi exception). Chỉ unlock lock của chính thread này,
            //    vì có thể đã hết leaseTime và lock đang thuộc về thread khác.
            if (locker.isHeldByCurrentThread()) {
                locker.unlock();
            }
        }
    }

    /** Local cache trước, miss thì đọc Redis rồi nạp ngược lên local cache. */
    private TicketDetailCache getFromCache(String cacheKey) {
        TicketDetailCache local = localCache.getIfPresent(cacheKey);
        if (local != null) {
            countCache("local");
            return local;
        }
        TicketDetailCache distributed = redisInfrasService.getObject(cacheKey, TicketDetailCache.class);
        if (distributed != null) {
            countCache("redis");
            localCache.put(cacheKey, distributed);
        }
        return distributed;
    }

    private void putToCache(String cacheKey, TicketDetailCache value) {
        Duration ttl = (value.data() == null)
                ? REDIS_NULL_TTL
                // cộng thêm 0-60s ngẫu nhiên để các key không hết hạn cùng lúc (chống cache avalanche)
                : REDIS_TTL.plusSeconds(ThreadLocalRandom.current().nextInt(60));
        redisInfrasService.setObject(cacheKey, value, ttl);
        localCache.put(cacheKey, value);
    }

    private TicketDetail loadFromDb(Long ticketId, Long detailId, String source) {
        countCache(source);
        log.info("Get ticket detail from DB: ticketId={}, detailId={}", ticketId, detailId);
        return ticketDetailDomainService.getTicketDetailByIdV2(ticketId, detailId);
    }

    /** Metric cho Grafana: ticket_detail_cache_total{source="local|redis|db|db_fallback"} */
    private void countCache(String source) {
        meterRegistry.counter("ticket.detail.cache", "source", source).increment();
    }

    private TicketDetailDTO toResponse(TicketDetail detail, Long ticketId, Long detailId) {
        if (detail == null) {
            throw new TicketNotFoundException(
                    "Ticket detail not found: ticketId=" + ticketId + ", detailId=" + detailId);
        }
        return TicketMapper.toDTO(detail);
    }
}
