using System.Diagnostics.CodeAnalysis;
using TicketBench.Model;

namespace TicketBench.Core;

/// <summary>In-process cache (max 10.000 entries, expire 10s after write = Caffeine config in Java).</summary>
public interface IL1Cache
{
    bool TryGet(string key, [NotNullWhen(true)] out CacheValue? value);
    void Put(string key, CacheValue value);
}

/// <summary>Distributed cache (Redis). GetAsync returns null on a miss (or an undecodable value).</summary>
public interface ICacheStore
{
    Task<CacheValue?> GetAsync(string key, CancellationToken ct);
    Task SetAsync(string key, CacheValue value, TimeSpan ttl, CancellationToken ct);
}

/// <summary>
/// Distributed lock. Returns null when <paramref name="wait"/> elapsed without acquiring the lock.
/// Disposing the handle releases the lock only if it is still ours (the lease may have expired).
/// </summary>
public interface ILocker
{
    Task<IAsyncDisposable?> TryLockAsync(string key, TimeSpan wait, TimeSpan lease);
}

/// <summary>Reads ticket_item by primary key; null when the row does not exist.</summary>
public interface ITicketRepo
{
    Task<TicketDetail?> FindByIdAsync(long id, CancellationToken ct);
}

/// <summary>The layer that answered a lookup (label <c>source</c> of ticket_detail_cache_total).</summary>
public enum CacheSource
{
    Local,
    Redis,
    Db,
    DbFallback,
}

public interface ICacheCounter
{
    void Inc(CacheSource source);
}
