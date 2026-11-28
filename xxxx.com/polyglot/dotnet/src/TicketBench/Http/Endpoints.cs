using System.Buffers;
using System.Diagnostics;
using System.Globalization;
using System.Text.Json;
using TicketBench.Core;
using TicketBench.Model;

namespace TicketBench.Http;

/// <summary>
/// <c>GET /ticket/{ticketId}/detail-v2/{detailId}</c>. Response body mirrors Java <c>ResultMessage</c>
/// + <c>GlobalExceptionHandler</c> (compact JSON).
/// </summary>
public static partial class Endpoints
{
    /// <summary>Marks the endpoint the request histogram instruments.</summary>
    private sealed class InstrumentedRoute
    {
        public static readonly InstrumentedRoute Instance = new();
    }

    public static IEndpointRouteBuilder MapTicketDetail(this IEndpointRouteBuilder app)
    {
        var svc = app.ServiceProvider.GetRequiredService<TicketDetailService>();
        var log = app.ServiceProvider.GetRequiredService<ILoggerFactory>().CreateLogger(typeof(Endpoints).FullName!);
        app.MapGet(TicketMetrics.DetailRoute, ctx => HandleAsync(ctx, svc, log))
            .WithMetadata(InstrumentedRoute.Instance);
        return app;
    }

    /// <summary>
    /// Records <c>http_server_requests_seconds</c> for the detail route (status as written by the handler).
    /// Must run after <c>UseRouting</c> so the matched endpoint is known.
    /// </summary>
    public static IApplicationBuilder UseDetailMetrics(this IApplicationBuilder app)
    {
        var metrics = app.ApplicationServices.GetRequiredService<TicketMetrics>();
        return app.Use(async (ctx, next) =>
        {
            if (ctx.GetEndpoint()?.Metadata.GetMetadata<InstrumentedRoute>() is null)
            {
                await next(ctx);
                return;
            }
            var start = Stopwatch.GetTimestamp();
            try
            {
                await next(ctx);
            }
            finally
            {
                metrics.Observe(ctx.Response.StatusCode, Stopwatch.GetElapsedTime(start).TotalSeconds);
            }
        });
    }

    private static async Task HandleAsync(HttpContext ctx, TicketDetailService svc, ILogger log)
    {
        var routeValues = ctx.Request.RouteValues;
        var ticketRaw = routeValues["ticketId"] as string ?? "";
        var detailRaw = routeValues["detailId"] as string ?? "";

        // Spring binds (and rejects) ticketId before detailId
        if (!TryParseId(ticketRaw, out var ticketId))
        {
            await WriteError(ctx, StatusCodes.Status400BadRequest, $"Invalid value for 'ticketId': {ticketRaw}");
            return;
        }
        if (!TryParseId(detailRaw, out var detailId))
        {
            await WriteError(ctx, StatusCodes.Status400BadRequest, $"Invalid value for 'detailId': {detailRaw}");
            return;
        }

        TicketDetail? detail;
        try
        {
            // Not ctx.RequestAborted (like Java, which never cancels): a request that holds the lock
            // keeps loading and fills the cache even if its client went away, so the waiters behind it
            // get a cache hit instead of falling back to the DB. The lock is released in every case.
            detail = await svc.GetDetailAsync(ticketId, detailId, CancellationToken.None);
        }
        catch (Exception e)
        {
            LogFailure(log, e, ticketId, detailId);
            await WriteError(ctx, StatusCodes.Status500InternalServerError, "Internal Server Error");
            return;
        }

        if (detail is null)
        {
            await WriteError(ctx, StatusCodes.Status404NotFound,
                $"Ticket detail not found: ticketId={ticketId}, detailId={detailId}");
            return;
        }
        var now = DateTime.Now;
        await Write(ctx, StatusCodes.Status200OK, new ResultMessage<TicketDetailDto>(200, "success", TicketMapper.ToDto(detail, now), now));
    }

    /// <summary>Like Java Long.parseLong: optional sign, ASCII digits, no whitespace.</summary>
    private static bool TryParseId(string raw, out long id) =>
        long.TryParse(raw, NumberStyles.AllowLeadingSign, CultureInfo.InvariantCulture, out id);

    private static Task WriteError(HttpContext ctx, int status, string message) =>
        Write(ctx, status, new ResultMessage<TicketDetailDto>(status, message, null, DateTime.Now));

    [ThreadStatic] private static ArrayBufferWriter<byte>? t_buffer;
    [ThreadStatic] private static Utf8JsonWriter? t_writer;

    /// <summary>
    /// Serializes into a per-thread reusable buffer (synchronously, no await in between), then copies it
    /// into the response pipe with a Content-Length — no chunked encoding, like Tomcat / Go / Rust.
    /// </summary>
    private static Task Write(HttpContext ctx, int status, in ResultMessage<TicketDetailDto> body)
    {
        var buffer = t_buffer ??= new ArrayBufferWriter<byte>(1024);
        buffer.ResetWrittenCount();
        var writer = t_writer ??= new Utf8JsonWriter(buffer, new JsonWriterOptions { Encoder = AppJson.Context.Options.Encoder });
        writer.Reset(buffer);
        JsonSerializer.Serialize(writer, body, AppJson.Context.ResultMessageTicketDetailDto);

        var response = ctx.Response;
        response.StatusCode = status;
        response.ContentType = "application/json";
        response.ContentLength = buffer.WrittenCount;
        response.BodyWriter.Write(buffer.WrittenSpan); // copied into the pipe; Kestrel flushes at request end
        return Task.CompletedTask;
    }

    [LoggerMessage(Level = LogLevel.Error, Message = "get ticket detail failed: ticketId={TicketId}, detailId={DetailId}")]
    private static partial void LogFailure(ILogger log, Exception e, long ticketId, long detailId);
}
