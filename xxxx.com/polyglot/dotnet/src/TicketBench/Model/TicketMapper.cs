namespace TicketBench.Model;

/// <summary>API representation; property order = Java TicketDetailDTO.</summary>
public readonly record struct TicketDetailDto(
    long Id,
    long TicketId,
    string Name,
    string? Description,
    int StockInitial,
    int StockAvailable,
    bool IsStockPrepared,
    long PriceOriginal,
    long PriceFlash,
    DateTime SaleStartTime,
    DateTime SaleEndTime,
    string Status,
    bool SoldOut,
    bool OnSale);

/// <summary>Java ResultMessage&lt;T&gt;(code, message, data, timestamp).</summary>
public readonly record struct ResultMessage<T>(int Code, string Message, T? Data, DateTime Timestamp) where T : struct;

public static class TicketMapper
{
    public const int StatusActive = 1;

    /// <summary>Java TicketStatus.fromCode(code).name().</summary>
    public static string StatusName(int code) => code switch
    {
        0 => "INACTIVE",
        StatusActive => "ACTIVE",
        2 => "CLOSED",
        _ => "UNKNOWN",
    };

    /// <summary>Java TicketMapper.toDTO(TicketDetail). A struct over the shared entity: no copies of strings.</summary>
    public static TicketDetailDto ToDto(TicketDetail d, DateTime now) => new(
        Id: d.Id,
        TicketId: d.ActivityId,
        Name: d.Name,
        Description: d.Description,
        StockInitial: d.StockInitial,
        StockAvailable: d.StockAvailable,
        IsStockPrepared: d.IsStockPrepared,
        PriceOriginal: d.PriceOriginal,
        PriceFlash: d.PriceFlash,
        SaleStartTime: d.SaleStartTime,
        SaleEndTime: d.SaleEndTime,
        Status: StatusName(d.Status),
        SoldOut: d.IsSoldOut,
        OnSale: d.IsOnSale(now));
}
