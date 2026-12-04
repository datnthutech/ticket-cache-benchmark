// .NET re-implementation of Java's ticket detail V2 flow
// (GET /ticket/{ticketId}/detail-v2/{detailId}), default port 1125.
// Env overrides: PORT (or ASPNETCORE_URLS), DB_DSN (MySqlConnector connection string), REDIS_ADDR.
using Prometheus;
using StackExchange.Redis;
using TicketBench.Core;
using TicketBench.Http;
using TicketBench.Infra;

PrometheusSetup.SuppressCollectorsOnce();

// content root = the app directory, so appsettings.json (Microsoft.AspNetCore=Warning: no per-request
// logging) is found whatever the working directory, e.g. `dotnet out/TicketBench.dll` from polyglot/dotnet
var builder = WebApplication.CreateBuilder(new WebApplicationOptions { Args = args, ContentRootPath = AppContext.BaseDirectory });

var port = Environment.GetEnvironmentVariable("PORT");
if (port is not null || string.IsNullOrEmpty(builder.Configuration["urls"]))
    builder.WebHost.UseUrls($"http://0.0.0.0:{port ?? "1125"}");
// no "Server: Kestrel" header: response byte parity with the other ports
builder.WebHost.ConfigureKestrel(o => o.AddServerHeader = false);

var services = builder.Services;
services.AddSingleton(Metrics.DefaultRegistry);
services.AddSingleton<TicketMetrics>();
services.AddSingleton<ICacheCounter>(sp => sp.GetRequiredService<TicketMetrics>());
services.AddSingleton<IL1Cache, L1MemoryCache>();
// infra singletons are created lazily, so tests that replace the ports never touch Redis/MySQL
services.AddSingleton<IConnectionMultiplexer>(_ =>
    ConnectionMultiplexer.Connect(Environment.GetEnvironmentVariable("REDIS_ADDR") ?? RedisStore.DefaultAddress));
services.AddSingleton<ICacheStore, RedisStore>();
services.AddSingleton<ILocker, RedLocker>();
services.AddSingleton(_ =>
    MySqlRepo.CreateDataSource(Environment.GetEnvironmentVariable("DB_DSN") ?? MySqlRepo.DefaultConnectionString));
services.AddSingleton<ITicketRepo, MySqlRepo>();
services.AddSingleton(sp => new TicketDetailService(
    sp.GetRequiredService<IL1Cache>(),
    sp.GetRequiredService<ICacheStore>(),
    sp.GetRequiredService<ILocker>(),
    sp.GetRequiredService<ITicketRepo>(),
    sp.GetRequiredService<ICacheCounter>(),
    TicketMetrics.Lang,
    sp.GetRequiredService<ILogger<TicketDetailService>>()));

var app = builder.Build();

app.UseRouting();
app.UseDetailMetrics();
app.MapTicketDetail();
app.MapMetrics("/metrics", app.Services.GetRequiredService<CollectorRegistry>());

app.Run();

public partial class Program;

internal static class PrometheusSetup
{
    private static int _done;

    /// <summary>
    /// Keep the process metrics on the default registry but drop the EventCounter/Meter adapters,
    /// which would otherwise listen to every runtime and ASP.NET Core meter on the hot path.
    /// </summary>
    public static void SuppressCollectorsOnce()
    {
        if (Interlocked.Exchange(ref _done, 1) != 0) return;
        Metrics.SuppressDefaultMetrics(new SuppressDefaultMetricOptions
        {
            SuppressProcessMetrics = false,
            SuppressDebugMetrics = true,
            SuppressEventCounters = true,
            SuppressMeters = true,
        });
    }
}
