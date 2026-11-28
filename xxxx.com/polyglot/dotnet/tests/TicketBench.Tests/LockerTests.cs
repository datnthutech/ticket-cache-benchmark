using System.Reflection;
using StackExchange.Redis;
using TicketBench.Infra;

namespace TicketBench.Tests;

/// <summary>RedLocker unlock handle against a fake (proxied) Redis whose unlock script fails.</summary>
public class LockerTests
{
    /// <summary>
    /// IDatabase / IConnectionMultiplexer stand-in: SET NX succeeds, the unlock script throws
    /// <see cref="Throw"/>, GetDatabase returns the proxied database; anything else is unexpected.
    /// </summary>
    public class FakeRedis : DispatchProxy
    {
        public Func<Exception> Throw = () => new InvalidOperationException("unset");
        public object? Db;
        public int ScriptCalls;

        protected override object? Invoke(MethodInfo? method, object?[]? args) => method!.Name switch
        {
            nameof(IDatabase.StringSetAsync) => Task.FromResult(true),
            nameof(IDatabase.ScriptEvaluateAsync) => Fail(),
            nameof(IConnectionMultiplexer.GetDatabase) => Db,
            _ => throw new NotSupportedException(method.Name),
        };

        private Task<RedisResult> Fail()
        {
            Interlocked.Increment(ref ScriptCalls);
            return Task.FromException<RedisResult>(Throw());
        }
    }

    private static (RedLocker Locker, FakeRedis Db) Locker(Func<Exception> unlockError)
    {
        var db = DispatchProxy.Create<IDatabase, FakeRedis>();
        var dbFake = (FakeRedis)(object)db;
        dbFake.Throw = unlockError;
        var mux = DispatchProxy.Create<IConnectionMultiplexer, FakeRedis>();
        ((FakeRedis)(object)mux).Db = db;
        return (new RedLocker(mux), dbFake);
    }

    public static TheoryData<string> UnlockErrors => ["redis-timeout", "timeout", "redis-connection"];

    private static Exception Make(string kind) => kind switch
    {
        "redis-timeout" => new RedisTimeoutException("Timeout performing EVAL", CommandStatus.Sent),
        "timeout" => new TimeoutException("timed out"),
        "redis-connection" => new RedisConnectionException(ConnectionFailureType.SocketFailure, "down"),
        _ => throw new ArgumentOutOfRangeException(nameof(kind)),
    };

    [Theory]
    [MemberData(nameof(UnlockErrors))]
    public async Task UnlockNeverThrows(string kind)
    {
        var (locker, db) = Locker(() => Make(kind));
        var handle = await locker.TryLockAsync("k", TimeSpan.FromSeconds(1), TimeSpan.FromSeconds(5));
        Assert.NotNull(handle);

        await handle.DisposeAsync(); // must swallow the failure (the 5s lease expires the lock)
        await handle.DisposeAsync(); // idempotent: no second unlock attempt
        Assert.Equal(1, db.ScriptCalls);
    }
}
