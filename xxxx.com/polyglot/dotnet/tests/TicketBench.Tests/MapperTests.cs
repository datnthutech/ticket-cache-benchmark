using System.Text.Json;
using TicketBench.Model;

namespace TicketBench.Tests;

public class MapperTests
{
    [Theory]
    [InlineData(0, "INACTIVE")]
    [InlineData(1, "ACTIVE")]
    [InlineData(2, "CLOSED")]
    [InlineData(7, "UNKNOWN")]
    [InlineData(-1, "UNKNOWN")]
    public void StatusName(int code, string expected) => Assert.Equal(expected, TicketMapper.StatusName(code));

    [Theory]
    [InlineData(0)]
    [InlineData(-1)]
    public void SoldOutWhenStockZeroOrNegative(int stock)
    {
        var d = Samples.Detail(stock: stock);
        Assert.True(d.IsSoldOut);
        Assert.True(TicketMapper.ToDto(d, Samples.SaleStart).SoldOut);
    }

    [Fact]
    public void NotSoldOutWithStock() => Assert.False(Samples.Detail().IsSoldOut);

    [Fact]
    public void OnSaleWindowAndConditions()
    {
        var d = Samples.Detail();
        Assert.True(d.IsOnSale(Samples.SaleStart));                      // now == start
        Assert.False(d.IsOnSale(Samples.SaleEnd));                       // now == end
        Assert.False(d.IsOnSale(Samples.SaleStart.AddTicks(-1)));        // before start
        Assert.True(d.IsOnSale(Samples.SaleEnd.AddTicks(-1)));           // just before end
        Assert.False(Samples.Detail(status: 0).IsOnSale(Samples.SaleStart)); // INACTIVE
        Assert.False(Samples.Detail(stock: 0).IsOnSale(Samples.SaleStart));  // sold out
        Assert.True(TicketMapper.ToDto(d, Samples.SaleStart).OnSale);
    }

    [Fact]
    public void DtoJsonShapeMatchesJava()
    {
        var json = JsonSerializer.Serialize(TicketMapper.ToDto(Samples.Detail(), Samples.SaleStart), AppJson.Context.TicketDetailDto);
        const string expected =
            """{"id":1,"ticketId":1,"name":"Ghế ngồi mềm điều hoà","description":"SE1 - toa 5, ghế mềm","stockInitial":1000,"stockAvailable":1000,"isStockPrepared":true,"priceOriginal":1200000,"priceFlash":900000,"saleStartTime":"2026-11-27T06:17:06","saleEndTime":"2026-12-28T06:17:06","status":"ACTIVE","soldOut":false,"onSale":true}""";
        Assert.Equal(expected, json);
    }

    [Fact]
    public void NullDescriptionSerializedAsNull()
    {
        var d = Samples.Detail() with { Description = null };
        var json = JsonSerializer.Serialize(TicketMapper.ToDto(d, Samples.SaleStart), AppJson.Context.TicketDetailDto);
        Assert.Contains("\"description\":null", json);
    }

    [Theory]
    [InlineData(0L, "2026-11-28T13:20:34")]
    [InlineData(6_580_000L, "2026-11-28T13:20:34.658")]        // whole millis -> 3 digits
    [InlineData(6_589_220L, "2026-11-28T13:20:34.658922")]     // whole micros -> 6 digits
    [InlineData(6_589_221L, "2026-11-28T13:20:34.658922100")]  // 100ns ticks -> 9 digits
    [InlineData(10L, "2026-11-28T13:20:34.000001")]
    public void LocalDateTimeFormatLikeJava(long fractionTicks, string expected)
    {
        var t = new DateTime(2026, 11, 28, 13, 20, 34).AddTicks(fractionTicks);
        Assert.Equal(expected, LocalDateTimeConverter.Format(t));
    }

    [Fact]
    public void CacheValueJsonRoundTrip()
    {
        var nullJson = JsonSerializer.Serialize(new CacheValue(null, 42), AppJson.Context.CacheValue);
        Assert.Equal("""{"data":null,"version":42}""", nullJson);

        var v = new CacheValue(Samples.Detail(), 1764310834000);
        var json = JsonSerializer.Serialize(v, AppJson.Context.CacheValue);
        var back = JsonSerializer.Deserialize(json, AppJson.Context.CacheValue);
        Assert.NotNull(back);
        Assert.Equal(v.Version, back.Version);
        Assert.Equal(v.Data, back.Data);
        Assert.Equal(DateTimeKind.Unspecified, back.Data!.SaleStartTime.Kind);
    }

    [Fact]
    public void ResultMessageCompact()
    {
        var msg = new ResultMessage<TicketDetailDto>(404, "Ticket detail not found: ticketId=1, detailId=9", null,
            new DateTime(2026, 11, 28, 13, 20, 34));
        var json = JsonSerializer.Serialize(msg, AppJson.Context.ResultMessageTicketDetailDto);
        Assert.Equal(
            """{"code":404,"message":"Ticket detail not found: ticketId=1, detailId=9","data":null,"timestamp":"2026-11-28T13:20:34"}""",
            json);
    }
}
