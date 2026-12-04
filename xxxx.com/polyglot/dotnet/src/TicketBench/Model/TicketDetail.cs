using System.Text.Json.Serialization;

namespace TicketBench.Model;

/// <summary>Domain entity for a ticket_item row (ActivityId = ticket id). Immutable: L1 shares instances.</summary>
public sealed record TicketDetail
{
    public long Id { get; init; }
    public required string Name { get; init; }
    public string? Description { get; init; } // nullable TEXT column
    public int StockInitial { get; init; }
    public int StockAvailable { get; init; }
    public bool IsStockPrepared { get; init; }
    public long PriceOriginal { get; init; }
    public long PriceFlash { get; init; }
    public DateTime SaleStartTime { get; init; } // machine-local wall time (Kind=Unspecified), like Java LocalDateTime
    public DateTime SaleEndTime { get; init; }
    public int Status { get; init; } // DB code: 0 INACTIVE, 1 ACTIVE, 2 CLOSED
    public long ActivityId { get; init; }

    /// <summary>Java: stockAvailable == null || stockAvailable &lt;= 0 (column is NOT NULL).</summary>
    [JsonIgnore]
    public bool IsSoldOut => StockAvailable <= 0;

    /// <summary>ACTIVE, not sold out, start &lt;= now &lt; end.</summary>
    public bool IsOnSale(DateTime now) =>
        Status == TicketMapper.StatusActive && !IsSoldOut && now >= SaleStartTime && now < SaleEndTime;
}

/// <summary>
/// What L1 and Redis hold (Java TicketDetailCache): a null CacheValue is a MISS,
/// a CacheValue with Data == null is a cached "not found".
/// </summary>
public sealed record CacheValue(TicketDetail? Data, long Version);
