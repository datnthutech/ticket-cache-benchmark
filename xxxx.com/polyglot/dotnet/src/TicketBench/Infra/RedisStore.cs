using System.Text.Json;
using StackExchange.Redis;
using TicketBench.Core;
using TicketBench.Model;

namespace TicketBench.Infra;

/// <summary>L2 cache: plain GET / SET EX of the JSON <c>{"data":...,"version":...}</c>.</summary>
public sealed partial class RedisStore(IConnectionMultiplexer redis, ILogger<RedisStore> log) : ICacheStore
{
    public const string DefaultAddress = "127.0.0.1:6319";

    private readonly IDatabase _db = redis.GetDatabase();

    /// <summary>
    /// Null on a miss. Like Java RedisInfrasService.getObject, an undecodable value is logged and
    /// treated as a miss; Redis errors propagate.
    /// </summary>
    public async Task<CacheValue?> GetAsync(string key, CancellationToken ct)
    {
        using var lease = await _db.StringGetLeaseAsync(key);
        if (lease is null) return null;
        try
        {
            return JsonSerializer.Deserialize(lease.Span, AppJson.Context.CacheValue);
        }
        catch (Exception e) when (e is JsonException or FormatException or NotSupportedException or InvalidOperationException)
        {
            LogDecodeError(key, e);
            return null;
        }
    }

    /// <summary>Like Java setObject: a serialize error is logged and swallowed; Redis errors propagate.</summary>
    public Task SetAsync(string key, CacheValue value, TimeSpan ttl, CancellationToken ct)
    {
        byte[] json;
        try
        {
            json = JsonSerializer.SerializeToUtf8Bytes(value, AppJson.Context.CacheValue);
        }
        catch (Exception e) when (e is JsonException or NotSupportedException or InvalidOperationException)
        {
            LogEncodeError(key, e);
            return Task.CompletedTask;
        }
        return _db.StringSetAsync(key, json, ttl);
    }

    [LoggerMessage(Level = LogLevel.Error, Message = "Redis getObject deserialize error: key={Key}")]
    private partial void LogDecodeError(string key, Exception e);

    [LoggerMessage(Level = LogLevel.Error, Message = "Redis setObject serialize error: key={Key}")]
    private partial void LogEncodeError(string key, Exception e);
}
