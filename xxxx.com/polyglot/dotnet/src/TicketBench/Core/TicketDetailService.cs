using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Logging.Abstractions;
using TicketBench.Model;

namespace TicketBench.Core;

/// <summary>Cache / lock parameters, identical to the Java V2 flow.</summary>
public static class CachePolicy
{
    public static readonly TimeSpan L1Ttl = TimeSpan.FromSeconds(10);
    public const int L1MaxSize = 10_000;
    public static readonly TimeSpan RedisTtl = TimeSpan.FromSeconds(600);
    public const int RedisTtlJitterSeconds = 60; // + random [0, 59] s
    public static readonly TimeSpan RedisNullTtl = TimeSpan.FromSeconds(60);
    public static readonly TimeSpan LockWait = TimeSpan.FromSeconds(1);
    public static readonly TimeSpan LockLease = TimeSpan.FromSeconds(5);
}

/// <summary>
/// Re-implements Java <c>TicketDetailAppServiceImpl.getTicketDetailByIdV2</c>:
/// L1 -> Redis -> distributed lock -> double-check -> DB -> put cache (null results included).
/// </summary>
public sealed partial class TicketDetailService(
    IL1Cache l1,
    ICacheStore store,
    ILocker locker,
    ITicketRepo repo,
    ICacheCounter counter,
    string lang,
    ILogger<TicketDetailService>? logger = null)
{
    private readonly ILogger _log = logger ?? NullLogger<TicketDetailService>.Instance;

    /// <summary><c>PRO_TICKET:{lang}:ITEM:{ticketId}:{detailId}</c></summary>
    public static string CacheKey(string lang, long ticketId, long detailId) =>
        $"PRO_TICKET:{lang}:ITEM:{ticketId}:{detailId}";

    /// <summary><c>PRO_LOCK:TICKET:{lang}:ITEM:{ticketId}:{detailId}</c></summary>
    public static string LockKey(string lang, long ticketId, long detailId) =>
        $"PRO_LOCK:TICKET:{lang}:ITEM:{ticketId}:{detailId}";

    /// <summary>
    /// Returns null when the detail does not exist (or belongs to another ticket).
    /// The L1 hit path completes synchronously without allocating beyond the cache key.
    /// </summary>
    public ValueTask<TicketDetail?> GetDetailAsync(long ticketId, long detailId, CancellationToken ct)
    {
        var key = CacheKey(lang, ticketId, detailId);
        // 1. local cache; a hit (even with Data == null) is final.
        if (l1.TryGet(key, out var local))
        {
            counter.Inc(CacheSource.Local);
            return ValueTask.FromResult(local.Data);
        }
        return LoadAsync(key, ticketId, detailId, ct);
    }

    private async ValueTask<TicketDetail?> LoadAsync(string key, long ticketId, long detailId, CancellationToken ct)
    {
        // 2. Redis
        var cached = await GetFromStoreAsync(key, ct);
        if (cached is not null) return cached.Data;

        // 3. distributed lock: only one request (across instances) goes to the DB for this key.
        var handle = await locker.TryLockAsync(LockKey(lang, ticketId, detailId), CachePolicy.LockWait, CachePolicy.LockLease);
        if (handle is null)
        {
            // waited too long: last cache try, then read the DB directly (degrade), no cache write.
            LogLockFallback(key);
            cached = await GetFromCacheAsync(key, ct);
            if (cached is not null) return cached.Data;
            return await LoadFromDbAsync(ticketId, detailId, CacheSource.DbFallback, ct);
        }

        // 9. always unlock (success, error or cancellation); the handle deletes the key only if
        // its token is still ours, and never observes the request's cancellation token.
        await using (handle)
        {
            // 4-5. double-check: the previous lock holder may have filled the cache.
            cached = await GetFromCacheAsync(key, ct);
            if (cached is not null) return cached.Data;

            // 6. DB
            var detail = await LoadFromDbAsync(ticketId, detailId, CacheSource.Db, ct);

            // 7. cache null results too (anti cache-penetration)
            await PutToCacheAsync(key, new CacheValue(detail, DateTimeOffset.UtcNow.ToUnixTimeMilliseconds()), ct);
            return detail;
        }
    }

    /// <summary>L1 first, then Redis (filling L1 on a Redis hit).</summary>
    private ValueTask<CacheValue?> GetFromCacheAsync(string key, CancellationToken ct)
    {
        if (l1.TryGet(key, out var local))
        {
            counter.Inc(CacheSource.Local);
            return ValueTask.FromResult<CacheValue?>(local);
        }
        return GetFromStoreAsync(key, ct);
    }

    private async ValueTask<CacheValue?> GetFromStoreAsync(string key, CancellationToken ct)
    {
        var v = await store.GetAsync(key, ct);
        if (v is not null)
        {
            counter.Inc(CacheSource.Redis);
            l1.Put(key, v);
        }
        return v;
    }

    private async Task PutToCacheAsync(string key, CacheValue value, CancellationToken ct)
    {
        var ttl = value.Data is null
            ? CachePolicy.RedisNullTtl
            // + 0..59s jitter so keys do not expire together (anti cache-avalanche)
            : CachePolicy.RedisTtl + TimeSpan.FromSeconds(Random.Shared.Next(CachePolicy.RedisTtlJitterSeconds));
        await store.SetAsync(key, value, ttl, ct);
        l1.Put(key, value);
    }

    private async Task<TicketDetail?> LoadFromDbAsync(long ticketId, long detailId, CacheSource source, CancellationToken ct)
    {
        counter.Inc(source);
        LogDbLoad(ticketId, detailId);
        var d = await repo.FindByIdAsync(detailId, ct);
        return d is not null && d.ActivityId == ticketId ? d : null;
    }

    [LoggerMessage(Level = LogLevel.Information, Message = "Get ticket detail from DB: ticketId={TicketId}, detailId={DetailId}")]
    private partial void LogDbLoad(long ticketId, long detailId);

    [LoggerMessage(Level = LogLevel.Warning, Message = "Cannot acquire lock, fallback DB: key={Key}")]
    private partial void LogLockFallback(string key);
}
