using System.Data;
using MySqlConnector;
using TicketBench.Core;
using TicketBench.Model;

namespace TicketBench.Infra;

/// <summary>
/// ticket_item by primary key via MySqlConnector (pool max 20). DATETIME columns are read as
/// DateTimeKind.Unspecified wall time, no timezone shift (like Java LocalDateTime).
/// </summary>
public sealed class MySqlRepo(MySqlDataSource dataSource) : ITicketRepo
{
    public const string DefaultConnectionString =
        "Server=localhost;Port=3316;Database=vetautet;User ID=root;Password=root1234";

    public const int MaxPoolSize = 20;

    private const string SelectById =
        "SELECT id,name,description,stock_initial,stock_available,is_stock_prepared,price_original,price_flash," +
        "sale_start_time,sale_end_time,status,activity_id FROM ticket_item WHERE id=@id";

    public static MySqlDataSource CreateDataSource(string connectionString) =>
        new(new MySqlConnectionStringBuilder(connectionString) { MaximumPoolSize = MaxPoolSize }.ConnectionString);

    public async Task<TicketDetail?> FindByIdAsync(long id, CancellationToken ct)
    {
        await using var conn = await dataSource.OpenConnectionAsync(ct);
        await using var cmd = new MySqlCommand(SelectById, conn);
        cmd.Parameters.AddWithValue("@id", id);
        await using var r = await cmd.ExecuteReaderAsync(CommandBehavior.SingleRow, ct);
        if (!await r.ReadAsync(ct)) return null;
        return new TicketDetail
        {
            Id = r.GetInt64(0),
            Name = r.GetString(1),
            Description = r.IsDBNull(2) ? null : r.GetString(2),
            StockInitial = r.GetInt32(3),
            StockAvailable = r.GetInt32(4),
            IsStockPrepared = r.GetBoolean(5),
            PriceOriginal = r.GetInt64(6),
            PriceFlash = r.GetInt64(7),
            SaleStartTime = r.GetDateTime(8),
            SaleEndTime = r.GetDateTime(9),
            Status = r.GetInt32(10),
            ActivityId = r.GetInt64(11),
        };
    }
}
