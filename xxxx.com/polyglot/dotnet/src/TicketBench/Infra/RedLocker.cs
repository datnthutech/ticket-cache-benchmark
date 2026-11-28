using System.Diagnostics;
using System.Security.Cryptography;
using StackExchange.Redis;
using TicketBench.Core;

namespace TicketBench.Infra;

/// <summary>
/// Single-node Redis lock: <c>SET key token NX PX lease</c>, retried every 10ms until <c>wait</c> elapses;
/// release = Lua compare-and-delete, so an expired lease never deletes another holder's lock.
/// The lease is fixed (no watchdog renewal), like Redisson <c>tryLock(wait, lease)</c>.
/// </summary>
public sealed class RedLocker(IConnectionMultiplexer redis) : ILocker
{
    /// <summary>Poll interval while waiting (Redisson uses pub/sub; we poll like redsync / the Rust port).</summary>
    private static readonly TimeSpan RetryDelay = TimeSpan.FromMilliseconds(10);

    private const string UnlockScript =
        "if redis.call('get',KEYS[1])==ARGV[1] then return redis.call('del',KEYS[1]) else return 0 end";

    private readonly IDatabase _db = redis.GetDatabase();

    public async Task<IAsyncDisposable?> TryLockAsync(string key, TimeSpan wait, TimeSpan lease)
    {
        var token = RandomNumberGenerator.GetHexString(32, lowercase: true);
        var started = Stopwatch.GetTimestamp();
        while (true)
        {
            if (await _db.StringSetAsync(key, token, lease, When.NotExists))
                return new Handle(_db, key, token);
            var remaining = wait - Stopwatch.GetElapsedTime(started);
            if (remaining <= TimeSpan.Zero) return null;
            await Task.Delay(remaining < RetryDelay ? remaining : RetryDelay);
        }
    }

    private sealed class Handle(IDatabase db, RedisKey key, RedisValue token) : IAsyncDisposable
    {
        private int _released;

        /// <summary>
        /// Deletes the key only if it still holds our token. Never takes a cancellation token, and
        /// never throws: an unlock failure must not mask the request's own outcome, and the lease
        /// (5s) expires the lock anyway.
        /// </summary>
        public async ValueTask DisposeAsync()
        {
            if (Interlocked.Exchange(ref _released, 1) != 0) return;
            try
            {
                await db.ScriptEvaluateAsync(UnlockScript, [key], [token]);
            }
            catch (RedisException)
            {
            }
            catch (TimeoutException) // RedisTimeoutException derives from TimeoutException, not RedisException
            {
            }
        }
    }
}
