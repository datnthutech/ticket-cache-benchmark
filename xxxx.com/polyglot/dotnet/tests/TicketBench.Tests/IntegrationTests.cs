using Microsoft.Extensions.Logging.Abstractions;
using MySqlConnector;
using StackExchange.Redis;
using TicketBench.Core;
using TicketBench.Infra;
using TicketBench.Model;

namespace TicketBench.Tests;

/// <summary>
/// Against the docker infra (MySQL :3316, Redis :6319), keys in the "dotnet-it" namespace.
/// Run: dotnet test --filter Category=Integration
/// </summary>
[Trait("Category", "Integration")]
public sealed class IntegrationTests : IAsyncLifetime
{
    private const string Lang = "dotnet-it";

    private ConnectionMultiplexer _redis = null!;
    private MySqlDataSource _mysql = null!;
    private IDatabase Db => _redis.GetDatabase();

    public async Task InitializeAsync()
    {
        _redis = await ConnectionMultiplexer.ConnectAsync(Environment.GetEnvironmentVariable("REDIS_ADDR") ?? RedisStore.DefaultAddress);
        _mysql = MySqlRepo.CreateDataSource(Environment.GetEnvironmentVariable("DB_DSN") ?? MySqlRepo.DefaultConnectionString);
    }

    public async Task DisposeAsync()
    {
        await _redis.DisposeAsync();
        await _mysql.DisposeAsync();
    }

    private sealed class CountingRepo(ITicketRepo inner) : ITicketRepo
    {
        private int _calls;
        public int Calls => Volatile.Read(ref _calls);

        public Task<TicketDetail?> FindByIdAsync(long id, CancellationToken ct)
        {
            Interlocked.Increment(ref _calls);
            return inner.FindByIdAsync(id, ct);
        }
    }

    [Fact]
    public async Task ConcurrentMissLoadsDbOnce()
    {
        var key = TicketDetailService.CacheKey(Lang, 1, 1);
        var lockKey = TicketDetailService.LockKey(Lang, 1, 1);
        await Db.KeyDeleteAsync([key, lockKey]);
        try
        {
            using var l1 = new L1MemoryCache();
            var repo = new CountingRepo(new MySqlRepo(_mysql));
            var counter = new FakeCounter();
            var svc = new TicketDetailService(l1, new RedisStore(_redis, NullLogger<RedisStore>.Instance),
                new RedLocker(_redis), repo, counter, Lang);

            const int n = 200;
            var start = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
            var tasks = Enumerable.Range(0, n).Select(_ => Task.Run(async () =>
            {
                await start.Task;
                return await svc.GetDetailAsync(1, 1, CancellationToken.None);
            })).ToArray();
            start.SetResult();
            var results = await Task.WhenAll(tasks);

            Assert.All(results, d => Assert.Equal(1, d?.Id));
            Assert.Equal(1, counter[CacheSource.Db]);
            Assert.Equal(1, repo.Calls);
            Assert.Equal(0, counter[CacheSource.DbFallback]);
            // each request ends with exactly one terminal source (db, or a local/redis hit)
            var total = Enum.GetValues<CacheSource>().Sum(s => counter[s]);
            Assert.True(total >= n, $"total counted = {total}");

            // the value really landed in Redis with the 10m+jitter TTL, and the lock is gone
            var ttl = await Db.KeyTimeToLiveAsync(key);
            Assert.NotNull(ttl);
            Assert.InRange(ttl.Value, TimeSpan.FromSeconds(590), TimeSpan.FromSeconds(659));
            Assert.False(await Db.KeyExistsAsync(lockKey));
        }
        finally
        {
            await Db.KeyDeleteAsync([key, lockKey]);
        }
    }

    [Fact]
    public async Task UnlockDoesNotReleaseForeignLock()
    {
        const string key = "PRO_LOCK:TICKET:dotnet-it:ITEM:unlock-test";
        await Db.KeyDeleteAsync(key);
        try
        {
            var locker = new RedLocker(_redis);
            var a = await locker.TryLockAsync(key, TimeSpan.FromSeconds(1), TimeSpan.FromMilliseconds(100));
            Assert.NotNull(a);
            var tokenA = (string?)await Db.StringGetAsync(key);

            await Task.Delay(250); // A's lease expires
            Assert.False(await Db.KeyExistsAsync(key));

            var b = await locker.TryLockAsync(key, TimeSpan.FromSeconds(1), TimeSpan.FromSeconds(5));
            Assert.NotNull(b);
            var tokenB = (string?)await Db.StringGetAsync(key);
            Assert.False(string.IsNullOrEmpty(tokenB));
            Assert.NotEqual(tokenA, tokenB);

            await a.DisposeAsync(); // must NOT delete B's lock
            Assert.Equal(tokenB, (string?)await Db.StringGetAsync(key));

            await b.DisposeAsync();
            Assert.False(await Db.KeyExistsAsync(key));
        }
        finally
        {
            await Db.KeyDeleteAsync(key);
        }
    }

    [Fact]
    public async Task TryLockTimesOutWhenHeld()
    {
        const string key = "PRO_LOCK:TICKET:dotnet-it:ITEM:timeout-test";
        await Db.KeyDeleteAsync(key);
        try
        {
            var locker = new RedLocker(_redis);
            await using var held = await locker.TryLockAsync(key, TimeSpan.FromSeconds(1), TimeSpan.FromSeconds(5));
            Assert.NotNull(held);
            var pttl = await Db.KeyTimeToLiveAsync(key);
            Assert.InRange(pttl!.Value, TimeSpan.FromSeconds(4), TimeSpan.FromSeconds(5));

            var began = DateTime.UtcNow;
            var second = await locker.TryLockAsync(key, TimeSpan.FromMilliseconds(300), TimeSpan.FromSeconds(5));
            var waited = DateTime.UtcNow - began;
            Assert.Null(second);
            Assert.InRange(waited, TimeSpan.FromMilliseconds(250), TimeSpan.FromSeconds(1));
        }
        finally
        {
            await Db.KeyDeleteAsync(key);
        }
    }

    [Fact]
    public async Task MySqlRepoReadsLocalTimes()
    {
        var repo = new MySqlRepo(_mysql);
        var d = await repo.FindByIdAsync(1, CancellationToken.None);
        Assert.NotNull(d);
        Assert.Equal(1, d.ActivityId);

        await using var conn = await _mysql.OpenConnectionAsync();
        await using var cmd = new MySqlCommand(
            "SELECT DATE_FORMAT(sale_start_time,'%Y-%m-%dT%H:%i:%s'), DATE_FORMAT(sale_end_time,'%Y-%m-%dT%H:%i:%s') FROM ticket_item WHERE id=1",
            conn);
        await using var r = await cmd.ExecuteReaderAsync();
        Assert.True(await r.ReadAsync());
        Assert.Equal(r.GetString(0), LocalDateTimeConverter.Format(d.SaleStartTime));
        Assert.Equal(r.GetString(1), LocalDateTimeConverter.Format(d.SaleEndTime));

        Assert.Null(await repo.FindByIdAsync(999999, CancellationToken.None));
    }

    [Fact]
    public async Task RedisStoreRoundTrip()
    {
        const string key = "PRO_TICKET:dotnet-it:ITEM:roundtrip";
        await Db.KeyDeleteAsync(key);
        try
        {
            var store = new RedisStore(_redis, NullLogger<RedisStore>.Instance);
            Assert.Null(await store.GetAsync(key, CancellationToken.None));

            await store.SetAsync(key, new CacheValue(null, 42), TimeSpan.FromSeconds(60), CancellationToken.None);
            Assert.Equal("""{"data":null,"version":42}""", (string?)await Db.StringGetAsync(key));
            var hit = await store.GetAsync(key, CancellationToken.None);
            Assert.Equal(new CacheValue(null, 42), hit);
            var ttl = await Db.KeyTimeToLiveAsync(key);
            Assert.InRange(ttl!.Value, TimeSpan.FromSeconds(1), TimeSpan.FromSeconds(60));

            var detail = Samples.Detail();
            await store.SetAsync(key, new CacheValue(detail, 7), TimeSpan.FromSeconds(60), CancellationToken.None);
            Assert.Equal(new CacheValue(detail, 7), await store.GetAsync(key, CancellationToken.None));
        }
        finally
        {
            await Db.KeyDeleteAsync(key);
        }
    }

    [Fact]
    public async Task RedisStoreUndecodableValueIsMiss()
    {
        const string key = "PRO_TICKET:dotnet-it:ITEM:garbage";
        try
        {
            await Db.StringSetAsync(key, "not json {", TimeSpan.FromSeconds(60));
            var store = new RedisStore(_redis, NullLogger<RedisStore>.Instance);
            Assert.Null(await store.GetAsync(key, CancellationToken.None));

            await Db.StringSetAsync(key, """{"data":{"saleStartTime":"yesterday"},"version":1}""", TimeSpan.FromSeconds(60));
            Assert.Null(await store.GetAsync(key, CancellationToken.None));
        }
        finally
        {
            await Db.KeyDeleteAsync(key);
        }
    }
}
