using System.Diagnostics.CodeAnalysis;
using Microsoft.Extensions.Caching.Memory;
using TicketBench.Core;
using TicketBench.Model;

namespace TicketBench.Infra;

/// <summary>
/// In-process cache: MemoryCache, max 10.000 entries (Size=1 each), expire 10s after write
/// (= Caffeine maximumSize/expireAfterWrite in Java). Values are immutable and shared, never copied.
/// </summary>
public sealed class L1MemoryCache : IL1Cache, IDisposable
{
    private static readonly MemoryCacheEntryOptions EntryOptions = new()
    {
        AbsoluteExpirationRelativeToNow = CachePolicy.L1Ttl,
        Size = 1,
    };

    private readonly MemoryCache _cache = new(new MemoryCacheOptions { SizeLimit = CachePolicy.L1MaxSize });

    public bool TryGet(string key, [NotNullWhen(true)] out CacheValue? value) => _cache.TryGetValue(key, out value) && value is not null;

    public void Put(string key, CacheValue value) => _cache.Set(key, value, EntryOptions);

    public int Count => _cache.Count;

    public void Dispose() => _cache.Dispose();
}
