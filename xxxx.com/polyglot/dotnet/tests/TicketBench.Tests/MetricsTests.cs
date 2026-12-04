using System.Diagnostics;
using System.Text;
using Microsoft.AspNetCore.Mvc.Testing;
using Microsoft.AspNetCore.Server.Kestrel.Core;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Options;
using Prometheus;
using TicketBench.Core;
using TicketBench.Http;

namespace TicketBench.Tests;

public class MetricsTests
{
    private static async Task<string> OpenMetrics(CollectorRegistry registry)
    {
        using var ms = new MemoryStream();
        await registry.CollectAndExportAsTextAsync(ms, ExpositionFormat.OpenMetricsText);
        return Encoding.UTF8.GetString(ms.ToArray());
    }

    /// <summary>
    /// With a trace context active (as under ASP.NET Core hosting), prometheus-net would by default
    /// attach a trace_id/span_id exemplar on every Observe/Inc; TicketMetrics must opt out.
    /// </summary>
    [Fact]
    public async Task NoExemplarsEvenWithActiveTrace()
    {
        var registry = Metrics.NewCustomRegistry();
        var metrics = new TicketMetrics(registry);
        using (var activity = new Activity("request").SetIdFormat(ActivityIdFormat.W3C).Start())
        {
            Assert.Same(activity, Activity.Current);
            metrics.Observe(200, 0.001);
            metrics.Observe(404, 0.002);
            metrics.Inc(CacheSource.Local);
        }

        var text = await OpenMetrics(registry);
        Assert.Contains("http_server_requests_seconds_count{", text);
        Assert.Contains("ticket_detail_cache_total{", text);
        Assert.DoesNotContain("trace_id", text);
        Assert.DoesNotContain("span_id", text);
    }

    [Fact]
    public void KestrelServerHeaderDisabled()
    {
        using var app = new TestApp();
        var kestrel = app.Services.GetRequiredService<IOptions<KestrelServerOptions>>().Value;
        Assert.False(kestrel.AddServerHeader);
    }
}
