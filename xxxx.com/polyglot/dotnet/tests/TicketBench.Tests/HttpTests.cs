using System.Globalization;
using System.Net;
using System.Text.Json;
using System.Text.RegularExpressions;
using Microsoft.AspNetCore.Hosting;
using Microsoft.AspNetCore.Mvc.Testing;
using Microsoft.AspNetCore.TestHost;
using Microsoft.Extensions.DependencyInjection;
using Prometheus;
using TicketBench.Core;
using TicketBench.Http;

namespace TicketBench.Tests;

/// <summary>Host with fake ports (no Redis/MySQL) and a private metrics registry per test.</summary>
internal sealed class TestApp : WebApplicationFactory<Program>
{
    public readonly FakeRepo Repo = new();
    public readonly CollectorRegistry Registry = Metrics.NewCustomRegistry();

    protected override void ConfigureWebHost(IWebHostBuilder builder) =>
        builder.ConfigureTestServices(services =>
        {
            services.AddSingleton<IL1Cache>(new FakeL1());
            services.AddSingleton<ICacheStore>(new FakeStore());
            services.AddSingleton<ILocker>(new FakeLocker());
            services.AddSingleton<ITicketRepo>(Repo);
            services.AddSingleton(Registry);
        });
}

public partial class HttpTests : IDisposable
{
    private const string Route = "/ticket/{ticketId}/detail-v2/{detailId}";
    private readonly TestApp _app = new();
    private readonly HttpClient _client;

    public HttpTests() => _client = _app.CreateClient();

    public void Dispose()
    {
        _client.Dispose();
        _app.Dispose();
    }

    private async Task<(HttpStatusCode Status, string Body, HttpResponseMessage Resp)> Get(string path)
    {
        var resp = await _client.GetAsync(path);
        return (resp.StatusCode, await resp.Content.ReadAsStringAsync(), resp);
    }

    private static JsonElement Json(string body) => JsonDocument.Parse(body).RootElement;

    private static void AssertError(string body, int code, string message)
    {
        var root = Json(body);
        Assert.Equal(JsonValueKind.Number, root.GetProperty("code").ValueKind);
        Assert.Equal(code, root.GetProperty("code").GetInt32());
        Assert.Equal(message, root.GetProperty("message").GetString());
        Assert.Equal(JsonValueKind.Null, root.GetProperty("data").ValueKind);
        Assert.Matches(TimestampRegex(), root.GetProperty("timestamp").GetString());
        Assert.DoesNotContain("\n", body);
    }

    [GeneratedRegex(@"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?$")]
    private static partial Regex TimestampRegex();

    [Fact]
    public async Task BadRequestTicketId()
    {
        var (status, body, _) = await Get("/ticket/abc/detail-v2/1");
        Assert.Equal(HttpStatusCode.BadRequest, status);
        AssertError(body, 400, "Invalid value for 'ticketId': abc");
    }

    [Fact]
    public async Task BadRequestDetailId()
    {
        var (status, body, _) = await Get("/ticket/1/detail-v2/x1");
        Assert.Equal(HttpStatusCode.BadRequest, status);
        AssertError(body, 400, "Invalid value for 'detailId': x1");
    }

    [Fact]
    public async Task BadRequestChecksTicketIdFirst()
    {
        var (status, body, _) = await Get("/ticket/abc/detail-v2/xyz");
        Assert.Equal(HttpStatusCode.BadRequest, status);
        AssertError(body, 400, "Invalid value for 'ticketId': abc");
    }

    [Fact]
    public async Task BadRequestRejectsWhitespaceAndOverflow()
    {
        var (status, body, _) = await Get("/ticket/99999999999999999999/detail-v2/1");
        Assert.Equal(HttpStatusCode.BadRequest, status);
        AssertError(body, 400, "Invalid value for 'ticketId': 99999999999999999999");

        (status, body, _) = await Get("/ticket/1/detail-v2/%201");
        Assert.Equal(HttpStatusCode.BadRequest, status);
        AssertError(body, 400, "Invalid value for 'detailId':  1");
    }

    [Fact]
    public async Task NotFound()
    {
        var (status, body, _) = await Get("/ticket/1/detail-v2/999999");
        Assert.Equal(HttpStatusCode.NotFound, status);
        AssertError(body, 404, "Ticket detail not found: ticketId=1, detailId=999999");
    }

    [Fact]
    public async Task OkCompactBody()
    {
        var (status, body, resp) = await Get("/ticket/1/detail-v2/1");
        Assert.Equal(HttpStatusCode.OK, status);
        Assert.DoesNotContain("\n", body);
        Assert.Equal("application/json", resp.Content.Headers.ContentType?.MediaType);        Assert.StartsWith(
            """{"code":200,"message":"success","data":{"id":1,"ticketId":1,"name":"Ghế ngồi mềm điều hoà",""",
            body);
        Assert.Contains(
            "\"saleStartTime\":\"2026-11-27T06:17:06\",\"saleEndTime\":\"2026-12-28T06:17:06\",\"status\":\"ACTIVE\",\"soldOut\":false,\"onSale\":",
            body);
        var root = Json(body);
        Assert.Equal(["code", "message", "data", "timestamp"], root.EnumerateObject().Select(p => p.Name));
        Assert.Matches(TimestampRegex(), root.GetProperty("timestamp").GetString());
        var ts = DateTime.ParseExact(root.GetProperty("timestamp").GetString()!, "yyyy-MM-ddTHH:mm:ss.FFFFFFF", CultureInfo.InvariantCulture);
        Assert.InRange(ts, DateTime.Now.AddMinutes(-1), DateTime.Now.AddMinutes(1)); // local wall clock, no offset
    }

    [Fact]
    public async Task ServiceErrorIs500()
    {
        _app.Repo.Error = new InvalidOperationException("boom");
        var (status, body, _) = await Get("/ticket/1/detail-v2/1");
        Assert.Equal(HttpStatusCode.InternalServerError, status);
        AssertError(body, 500, "Internal Server Error");
    }

    [Fact]
    public async Task OtherMethodsNotRouted()
    {
        var resp = await _client.PostAsync("/ticket/1/detail-v2/1", null);
        Assert.Equal(HttpStatusCode.MethodNotAllowed, resp.StatusCode);
    }

    // ---------- metrics ----------

    private async Task<string> Scrape()
    {
        var (status, body, _) = await Get("/metrics");
        Assert.Equal(HttpStatusCode.OK, status);
        return body;
    }

    private static string Series(string status) =>
        $"method=\"GET\",uri=\"{Route}\",status=\"{status}\",lang=\"dotnet\"";

    [Fact]
    public async Task RequestHistogramLabels()
    {
        await Get("/ticket/1/detail-v2/1");
        await Get("/ticket/1/detail-v2/1");
        await Get("/ticket/1/detail-v2/999999");
        await Get("/ticket/abc/detail-v2/1");
        await Get("/metrics"); // not instrumented

        var text = await Scrape();
        Assert.Contains("# TYPE http_server_requests_seconds histogram", text);
        Assert.Contains($"http_server_requests_seconds_count{{{Series("200")}}} 2", text);
        Assert.Contains($"http_server_requests_seconds_count{{{Series("404")}}} 1", text);
        Assert.Contains($"http_server_requests_seconds_count{{{Series("400")}}} 1", text);
        Assert.Contains($"http_server_requests_seconds_sum{{{Series("200")}}} ", text);
        Assert.DoesNotContain("status=\"500\"", text); // series are created lazily
        var uris = Regex.Matches(text, "^http_server_requests_seconds_count\\{.*uri=\"([^\"]*)\"", RegexOptions.Multiline)
            .Select(m => m.Groups[1].Value).Distinct();
        Assert.Equal([Route], uris);
    }

    [Fact]
    public async Task HistogramBucketsMatchContract()
    {
        var contract = ContractBuckets();
        Assert.Equal(67, contract.Length);
        Assert.Equal(contract, TicketMetrics.LatencyBuckets);

        await Get("/ticket/1/detail-v2/1");
        var text = await Scrape();
        var exported = Regex.Matches(text, $"^http_server_requests_seconds_bucket\\{{{Regex.Escape(Series("200"))},le=\"([^\"]+)\"\\}}", RegexOptions.Multiline)
            .Select(m => m.Groups[1].Value)
            .ToList();
        Assert.Equal("+Inf", exported[^1]);
        Assert.Equal(contract, exported.SkipLast(1).Select(v => double.Parse(v, CultureInfo.InvariantCulture)));
    }

    [Fact]
    public async Task CacheCounterSeriesPreCreated()
    {
        var text = await Scrape();
        foreach (var source in new[] { "local", "redis", "db", "db_fallback" })
            Assert.Contains($"ticket_detail_cache_total{{source=\"{source}\",lang=\"dotnet\"}} 0", text);

        await Get("/ticket/1/detail-v2/1"); // miss -> db
        await Get("/ticket/1/detail-v2/1"); // L1 hit -> local
        text = await Scrape();
        Assert.Contains("ticket_detail_cache_total{source=\"db\",lang=\"dotnet\"} 1", text);
        Assert.Contains("ticket_detail_cache_total{source=\"local\",lang=\"dotnet\"} 1", text);
    }

    internal static double[] ContractBuckets()
    {
        var dir = new DirectoryInfo(AppContext.BaseDirectory);
        while (dir is not null && !File.Exists(Path.Combine(dir.FullName, "contract", "latency-buckets.txt")))
            dir = dir.Parent;
        Assert.NotNull(dir);
        return File.ReadLines(Path.Combine(dir.FullName, "contract", "latency-buckets.txt"))
            .Select(l => l.Trim())
            .Where(l => l.Length > 0 && !l.StartsWith('#'))
            .Select(l => double.Parse(l, NumberStyles.Float, CultureInfo.InvariantCulture))
            .ToArray();
    }
}
