using System.Globalization;
using System.Text.Encodings.Web;
using System.Text.Json;
using System.Text.Json.Serialization;

namespace TicketBench.Model;

/// <summary>Source-generated System.Text.Json metadata (camelCase, compact).</summary>
[JsonSourceGenerationOptions(JsonSerializerDefaults.Web, WriteIndented = false, NumberHandling = JsonNumberHandling.Strict)]
[JsonSerializable(typeof(CacheValue))]
[JsonSerializable(typeof(TicketDetailDto))]
[JsonSerializable(typeof(ResultMessage<TicketDetailDto>))]
public sealed partial class AppJsonContext : JsonSerializerContext;

public static class AppJson
{
    /// <summary>
    /// Raw UTF-8 output like Jackson (no \uXXXX for Vietnamese text), local date-times without offset.
    /// </summary>
    public static readonly AppJsonContext Context = new(new JsonSerializerOptions(JsonSerializerDefaults.Web)
    {
        WriteIndented = false,
        NumberHandling = JsonNumberHandling.Strict,
        Encoder = JavaScriptEncoder.UnsafeRelaxedJsonEscaping,
        Converters = { new LocalDateTimeConverter() },
    });
}

/// <summary>
/// Java LocalDateTime.toString(): <c>yyyy-MM-ddTHH:mm:ss</c>, fraction omitted when zero,
/// otherwise 3, 6 or 9 digits. Never an offset; the value is the machine-local wall time.
/// </summary>
public sealed class LocalDateTimeConverter : JsonConverter<DateTime>
{
    private const int MaxLength = 29; // yyyy-MM-ddTHH:mm:ss.fffffffff

    public static string Format(DateTime value)
    {
        Span<byte> buf = stackalloc byte[MaxLength];
        return System.Text.Encoding.ASCII.GetString(buf[..Format(value, buf)]);
    }

    /// <summary>Writes ASCII into <paramref name="utf8"/> (at least 29 bytes); returns the length.</summary>
    public static int Format(DateTime value, Span<byte> utf8)
    {
        if (!value.TryFormat(utf8, out var n, "yyyy-MM-ddTHH:mm:ss", CultureInfo.InvariantCulture))
            throw new FormatException("buffer too small");
        // DateTime resolution is 100ns (7 digits); Java prints millis, micros or nanos, whichever is exact.
        var fraction = (int)(value.Ticks % TimeSpan.TicksPerSecond);
        if (fraction == 0) return n;
        var (v, digits) = fraction % 10_000 == 0 ? (fraction / 10_000, 3)
            : fraction % 10 == 0 ? (fraction / 10, 6)
            : (fraction * 100, 9);
        utf8[n++] = (byte)'.';
        for (var i = n + digits - 1; i >= n; i--, v /= 10)
            utf8[i] = (byte)('0' + v % 10);
        return n + digits;
    }

    public override void Write(Utf8JsonWriter writer, DateTime value, JsonSerializerOptions options)
    {
        Span<byte> buf = stackalloc byte[MaxLength];
        writer.WriteStringValue(buf[..Format(value, buf)]);
    }

    public override DateTime Read(ref Utf8JsonReader reader, Type typeToConvert, JsonSerializerOptions options) =>
        DateTime.SpecifyKind(
            DateTime.Parse(reader.GetString()!, CultureInfo.InvariantCulture, DateTimeStyles.RoundtripKind),
            DateTimeKind.Unspecified);
}
