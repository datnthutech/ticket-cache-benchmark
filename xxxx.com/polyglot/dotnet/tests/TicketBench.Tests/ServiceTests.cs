using TicketBench.Core;
using TicketBench.Model;

namespace TicketBench.Tests;

/// <summary>Shared test matrix (shared-tests.md) on the core algorithm, with fakes.</summary>
public class ServiceTests
{
    private const string Lang = "dotnet";

    private readonly FakeL1 _l1 = new();
    private readonly FakeStore _store = new();
    private readonly FakeLocker _locker = new();
    private readonly FakeRepo _repo = new();
    private readonly FakeCounter _counter = new();
    private readonly TicketDetailService _svc;

    public ServiceTests() => _svc = new TicketDetailService(_l1, _store, _locker, _repo, _counter, Lang);

    private Task<TicketDetail?> Get(long ticketId, long detailId) =>
        _svc.GetDetailAsync(ticketId, detailId, CancellationToken.None).AsTask();

    [Fact]
    public async Task L1HitSkipsRedisAndDb()
    {
        await Get(1, 1);
        var getsAfterFirst = _store.Gets; // first call: get + double-check after lock (as Java)
        var d = await Get(1, 1);

        Assert.NotNull(d);
        Assert.Equal(1, d.Id);
        Assert.Equal(getsAfterFirst, _store.Gets);
        Assert.Equal(1, _repo.Calls);
        Assert.Equal(1, _counter[CacheSource.Local]);
    }

    [Fact]
    public async Task L2HitFillsL1()
    {
        _store.Map[TicketDetailService.CacheKey(Lang, 1, 1)] = new CacheValue(Samples.Detail(), 1);

        var d = await Get(1, 1);

        Assert.NotNull(d);
        Assert.Equal(1, d.Id);
        Assert.Equal(0, _repo.Calls);
        Assert.Equal(1, _counter[CacheSource.Redis]);
        Assert.Empty(_locker.Calls);

        await Get(1, 1);
        Assert.Equal(1, _counter[CacheSource.Local]);
        Assert.Equal(1, _store.Gets);
    }

    [Fact]
    public async Task MissLoadsDbAndPutsCache()
    {
        var d = await Get(1, 1);

        Assert.NotNull(d);
        Assert.Equal(1, d.Id);
        Assert.Equal(1, _repo.Calls);
        Assert.Equal(1, _counter[CacheSource.Db]);
        var set = Assert.Single(_store.Sets);
        Assert.Equal("PRO_TICKET:dotnet:ITEM:1:1", set.Key);
        Assert.InRange(set.Ttl, TimeSpan.FromSeconds(600), TimeSpan.FromSeconds(659));
        Assert.NotNull(set.Value.Data);
        Assert.True(set.Value.Version > 0);
        Assert.True(_l1.Contains("PRO_TICKET:dotnet:ITEM:1:1"));
        Assert.Equal(1, _locker.UnlockCalls);
        var call = Assert.Single(_locker.Calls);
        Assert.Equal(TimeSpan.FromSeconds(1), call.Wait);
        Assert.Equal(TimeSpan.FromSeconds(5), call.Lease);
    }

    [Fact]
    public async Task JitterCoversWholeRange()
    {
        // 600s + random[0,59]s: over many loads, every TTL stays in range and they are not all equal
        var ttls = new HashSet<TimeSpan>();
        for (var i = 0; i < 200; i++)
        {
            var store = new FakeStore();
            var svc = new TicketDetailService(new FakeL1(), store, new FakeLocker(), _repo, _counter, Lang);
            await svc.GetDetailAsync(1, 1, CancellationToken.None);
            var ttl = Assert.Single(store.Sets).Ttl;
            Assert.InRange(ttl, TimeSpan.FromSeconds(600), TimeSpan.FromSeconds(659));
            Assert.Equal(0, ttl.Ticks % TimeSpan.TicksPerSecond);
            ttls.Add(ttl);
        }
        Assert.True(ttls.Count > 1);
    }

    [Fact]
    public async Task NotFoundCachedWith60sTtl()
    {
        _repo.Map.Clear();

        Assert.Null(await Get(1, 999999));
        var set = Assert.Single(_store.Sets);
        Assert.Equal(TimeSpan.FromSeconds(60), set.Ttl);
        Assert.Null(set.Value.Data);

        Assert.Null(await Get(1, 999999));
        Assert.Equal(1, _repo.Calls);
    }

    [Fact]
    public async Task ActivityMismatchIsNotFound()
    {
        _repo.Map[1] = Samples.Detail(activityId: 2);
        Assert.Null(await Get(1, 1));
    }

    [Fact]
    public async Task LockTimeoutFallsBackToDb()
    {
        _locker.Deny = true;

        var d = await Get(1, 1);

        Assert.NotNull(d);
        Assert.Equal(1, _repo.Calls);
        Assert.Equal(1, _counter[CacheSource.DbFallback]);
        Assert.Equal(0, _counter[CacheSource.Db]);
        Assert.Empty(_store.Sets);
        Assert.Equal(0, _l1.Puts);
        Assert.Equal(0, _locker.UnlockCalls);
    }

    [Fact]
    public async Task DoubleCheckAfterLock()
    {
        _store.GetQueue.Enqueue(null);
        _store.GetQueue.Enqueue(new CacheValue(Samples.Detail(), 1));

        var d = await Get(1, 1);

        Assert.NotNull(d);
        Assert.Equal(1, d.Id);
        Assert.Equal(0, _repo.Calls);
        Assert.Equal(1, _locker.UnlockCalls);
    }

    [Fact]
    public async Task LockReleasedOnDbError()
    {
        var boom = new InvalidOperationException("db down");
        _repo.Error = boom;

        var ex = await Assert.ThrowsAsync<InvalidOperationException>(() => Get(1, 1));

        Assert.Same(boom, ex);
        Assert.Equal(1, _locker.UnlockCalls);
        Assert.Empty(_store.Sets);
    }

    [Fact]
    public async Task CacheKeyIncludesLang()
    {
        Assert.Equal("PRO_TICKET:dotnet:ITEM:1:1", TicketDetailService.CacheKey(Lang, 1, 1));
        Assert.Equal("PRO_LOCK:TICKET:dotnet:ITEM:1:1", TicketDetailService.LockKey(Lang, 1, 1));

        await Get(1, 1);
        Assert.Equal("PRO_TICKET:dotnet:ITEM:1:1", _store.GetKeys[0]);
        Assert.Equal("PRO_LOCK:TICKET:dotnet:ITEM:1:1", _locker.Calls[0].Key);
    }
}
