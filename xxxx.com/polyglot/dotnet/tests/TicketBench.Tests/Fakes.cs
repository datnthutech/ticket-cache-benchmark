using System.Diagnostics.CodeAnalysis;
using TicketBench.Core;
using TicketBench.Model;

namespace TicketBench.Tests;

internal static class Samples
{
    public static readonly DateTime SaleStart = new(2026, 11, 27, 6, 17, 6);
    public static readonly DateTime SaleEnd = new(2026, 12, 28, 6, 17, 6);

    public static TicketDetail Detail(long id = 1, long activityId = 1, int stock = 1000, int status = 1) => new()
    {
        Id = id,
        Name = "Ghế ngồi mềm điều hoà",
        Description = "SE1 - toa 5, ghế mềm",
        StockInitial = 1000,
        StockAvailable = stock,
        IsStockPrepared = true,
        PriceOriginal = 1_200_000,
        PriceFlash = 900_000,
        SaleStartTime = SaleStart,
        SaleEndTime = SaleEnd,
        Status = status,
        ActivityId = activityId,
    };
}

internal sealed class FakeL1 : IL1Cache
{
    private readonly Dictionary<string, CacheValue> _m = new();
    public int Puts { get; private set; }

    public bool TryGet(string key, [NotNullWhen(true)] out CacheValue? value)
    {
        lock (_m) return _m.TryGetValue(key, out value);
    }

    public void Put(string key, CacheValue value)
    {
        lock (_m)
        {
            Puts++;
            _m[key] = value;
        }
    }

    public bool Contains(string key)
    {
        lock (_m) return _m.ContainsKey(key);
    }
}

internal sealed class FakeStore : ICacheStore
{
    public readonly Dictionary<string, CacheValue> Map = new();
    public readonly List<string> GetKeys = new();
    public readonly List<(string Key, CacheValue Value, TimeSpan Ttl)> Sets = new();

    /// <summary>When non-empty, GetAsync dequeues from here instead of reading Map.</summary>
    public readonly Queue<CacheValue?> GetQueue = new();

    public int Gets
    {
        get { lock (this) return GetKeys.Count; }
    }

    public Task<CacheValue?> GetAsync(string key, CancellationToken ct)
    {
        lock (this)
        {
            GetKeys.Add(key);
            if (GetQueue.Count > 0) return Task.FromResult(GetQueue.Dequeue());
            return Task.FromResult(Map.GetValueOrDefault(key));
        }
    }

    public Task SetAsync(string key, CacheValue value, TimeSpan ttl, CancellationToken ct)
    {
        lock (this)
        {
            Sets.Add((key, value, ttl));
            Map[key] = value;
        }
        return Task.CompletedTask;
    }
}

internal sealed class FakeLocker : ILocker
{
    public bool Deny;
    public readonly List<(string Key, TimeSpan Wait, TimeSpan Lease)> Calls = new();
    private int _unlocks;
    public int UnlockCalls => Volatile.Read(ref _unlocks);

    public Task<IAsyncDisposable?> TryLockAsync(string key, TimeSpan wait, TimeSpan lease)
    {
        lock (Calls) Calls.Add((key, wait, lease));
        return Task.FromResult<IAsyncDisposable?>(Deny ? null : new Handle(this));
    }

    private sealed class Handle(FakeLocker owner) : IAsyncDisposable
    {
        public ValueTask DisposeAsync()
        {
            Interlocked.Increment(ref owner._unlocks);
            return ValueTask.CompletedTask;
        }
    }
}

internal sealed class FakeRepo : ITicketRepo
{
    public readonly Dictionary<long, TicketDetail> Map = new() { [1] = Samples.Detail() };
    public Exception? Error;
    private int _calls;
    public int Calls => Volatile.Read(ref _calls);

    public Task<TicketDetail?> FindByIdAsync(long id, CancellationToken ct)
    {
        Interlocked.Increment(ref _calls);
        if (Error is not null) return Task.FromException<TicketDetail?>(Error);
        return Task.FromResult(Map.GetValueOrDefault(id));
    }
}

internal sealed class FakeCounter : ICacheCounter
{
    private readonly int[] _counts = new int[Enum.GetValues<CacheSource>().Length];
    public void Inc(CacheSource source) => Interlocked.Increment(ref _counts[(int)source]);
    public int this[CacheSource source] => Volatile.Read(ref _counts[(int)source]);
}
