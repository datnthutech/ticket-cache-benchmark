package infra

import (
	"context"
	"database/sql"
	"errors"

	_ "github.com/go-sql-driver/mysql"

	"ticketbench/internal/ticket"
)

// DefaultDSN: parseTime + loc=Local so DATETIME columns are read as machine-local wall time (like Java LocalDateTime).
const DefaultDSN = "root:root1234@tcp(localhost:3316)/vetautet?parseTime=true&loc=Local"

const maxOpenConns = 20

func OpenMySQL(dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxOpenConns)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

const selectByID = "SELECT id,name,description,stock_initial,stock_available,is_stock_prepared,price_original,price_flash,sale_start_time,sale_end_time,status,activity_id FROM ticket_item WHERE id=?"

type MySQLRepo struct {
	db *sql.DB
}

func NewMySQLRepo(db *sql.DB) *MySQLRepo { return &MySQLRepo{db: db} }

func (r *MySQLRepo) FindByID(ctx context.Context, id int64) (*ticket.TicketDetail, error) {
	var (
		d    ticket.TicketDetail
		desc sql.NullString
	)
	err := r.db.QueryRowContext(ctx, selectByID, id).Scan(
		&d.ID, &d.Name, &desc, &d.StockInitial, &d.StockAvailable, &d.IsStockPrepared,
		&d.PriceOriginal, &d.PriceFlash, &d.SaleStartTime, &d.SaleEndTime, &d.Status, &d.ActivityID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if desc.Valid {
		d.Description = &desc.String
	}
	return &d, nil
}
