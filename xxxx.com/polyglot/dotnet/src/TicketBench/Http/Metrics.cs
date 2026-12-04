using Prometheus;
using TicketBench.Core;

namespace TicketBench.Http;

/// <summary>
/// Request histogram (same name / labels / buckets as Java's Micrometer <c>http_server_requests_seconds</c>)
/// and the <c>ticket_detail_cache_total{source}</c> counter, both labelled <c>lang="dotnet"</c>.
/// </summary>
public sealed class TicketMetrics : ICacheCounter
{
    public const string Lang = "dotnet";

    /// <summary><c>uri</c> label = route template, like Spring.</summary>
    public const string DetailRoute = "/ticket/{ticketId}/detail-v2/{detailId}";

    /// <summary>
    /// Exactly the 67 <c>le</c> bounds of polyglot/contract/latency-buckets.txt (copied from Java);
    /// HttpTests.HistogramBucketsMatchContract keeps them in sync.
    /// </summary>
    public static readonly double[] LatencyBuckets =
    [
        1.0E-4, 1.09226E-4, 1.31071E-4, 1.52916E-4, 1.74761E-4, 1.96606E-4, 2.18451E-4, 2.40296E-4,
        2.62144E-4, 3.49525E-4, 4.36906E-4, 5.24287E-4, 6.11668E-4, 6.99049E-4, 7.8643E-4, 8.73811E-4,
        9.61192E-4, 0.001048576, 0.001398101, 0.001747626, 0.002097151, 0.002446676, 0.002796201,
        0.003145726, 0.003495251, 0.003844776, 0.004194304, 0.005592405, 0.006990506, 0.008388607,
        0.009786708, 0.011184809, 0.01258291, 0.013981011, 0.015379112, 0.016777216, 0.022369621,
        0.027962026, 0.033554431, 0.039146836, 0.044739241, 0.05, 0.050331646, 0.055924051, 0.061516456,
        0.067108864, 0.089478485, 0.1, 0.111848106, 0.134217727, 0.156587348, 0.178956969, 0.2,
        0.20132659, 0.223696211, 0.246065832, 0.268435456, 0.357913941, 0.447392426, 0.5, 0.536870911,
        0.626349396, 0.715827881, 0.805306366, 0.894784851, 0.984263336, 1.0,
    ];

    /// <summary>Statuses the endpoint produces; their series are resolved once, lazily (no phantom zero series).</summary>
    private static readonly int[] KnownStatuses = [200, 400, 404, 500];

    private readonly Histogram _requests;
    private readonly Histogram.Child?[] _byStatus = new Histogram.Child?[KnownStatuses.Length];
    private readonly Counter.Child[] _bySource;

    public TicketMetrics(CollectorRegistry registry)
    {
        var factory = Metrics.WithCustomRegistry(registry);
        // no trace_id/span_id exemplars: the default reads Activity.Current and formats trace ids on
        // every Observe/Inc, a per-request cost the other ports do not pay
        factory.ExemplarBehavior = ExemplarBehavior.NoExemplars();
        _requests = factory.CreateHistogram(
            "http_server_requests_seconds",
            "Duration of HTTP server requests",
            ["method", "uri", "status", "lang"],
            new HistogramConfiguration { Buckets = LatencyBuckets });
        var cache = factory.CreateCounter(
            "ticket_detail_cache_total",
            "Ticket detail lookups by the layer that answered (local|redis|db|db_fallback)",
            ["source", "lang"]);
        // pre-created at startup (ruling R6): the four series are exported as 0 before any traffic
        _bySource = Enum.GetValues<CacheSource>().Select(s => cache.WithLabels(SourceLabel(s), Lang)).ToArray();
    }

    public static string SourceLabel(CacheSource source) => source switch
    {
        CacheSource.Local => "local",
        CacheSource.Redis => "redis",
        CacheSource.Db => "db",
        CacheSource.DbFallback => "db_fallback",
        _ => throw new ArgumentOutOfRangeException(nameof(source)),
    };

    public void Inc(CacheSource source) => _bySource[(int)source].Inc();

    public void Observe(int status, double seconds)
    {
        var i = Array.IndexOf(KnownStatuses, status);
        var child = i < 0 ? Resolve(status) : _byStatus[i] ??= Resolve(status);
        child.Observe(seconds);
    }

    private Histogram.Child Resolve(int status) => _requests.WithLabels("GET", DetailRoute, status.ToString(), Lang);
}
