package ticket

import (
	"strconv"
	"time"
)

// TicketDetail is the domain entity for a ticket_item row (activityId = ticket.id).
type TicketDetail struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	Description     *string   `json:"description"` // nullable TEXT column
	StockInitial    int32     `json:"stockInitial"`
	StockAvailable  int32     `json:"stockAvailable"`
	IsStockPrepared bool      `json:"isStockPrepared"`
	PriceOriginal   int64     `json:"priceOriginal"`
	PriceFlash      int64     `json:"priceFlash"`
	SaleStartTime   time.Time `json:"saleStartTime"`
	SaleEndTime     time.Time `json:"saleEndTime"`
	Status          int       `json:"status"` // DB code: 0 INACTIVE, 1 ACTIVE, 2 CLOSED
	ActivityID      int64     `json:"activityId"`
}

const statusActive = 1

// StatusName mirrors Java TicketStatus.fromCode(code).name().
func StatusName(code int) string {
	switch code {
	case 0:
		return "INACTIVE"
	case 1:
		return "ACTIVE"
	case 2:
		return "CLOSED"
	default:
		return "UNKNOWN"
	}
}

// IsSoldOut mirrors Java: stockAvailable == null || stockAvailable <= 0 (column is NOT NULL).
func (d *TicketDetail) IsSoldOut() bool { return d.StockAvailable <= 0 }

// IsOnSale: ACTIVE, not sold out, start <= now < end.
func (d *TicketDetail) IsOnSale(now time.Time) bool {
	return d.Status == statusActive &&
		!d.IsSoldOut() &&
		!now.Before(d.SaleStartTime) && now.Before(d.SaleEndTime)
}

// LocalDateTime marshals as an ISO-8601 local date-time without offset, like Java LocalDateTime.
type LocalDateTime time.Time

func (t LocalDateTime) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, 32)
	b = append(b, '"')
	b = appendLocalDateTime(b, time.Time(t))
	return append(b, '"'), nil
}

// FormatLocalDateTime formats like Java LocalDateTime.toString(): seconds always present,
// fraction omitted when zero, otherwise 3, 6 or 9 digits.
func FormatLocalDateTime(t time.Time) string {
	return string(appendLocalDateTime(make([]byte, 0, 32), t))
}

func appendLocalDateTime(b []byte, t time.Time) []byte {
	b = t.AppendFormat(b, "2006-01-02T15:04:05")
	ns := t.Nanosecond()
	switch {
	case ns == 0:
	case ns%1_000_000 == 0:
		b = appendFrac(b, ns/1_000_000, 3)
	case ns%1_000 == 0:
		b = appendFrac(b, ns/1_000, 6)
	default:
		b = appendFrac(b, ns, 9)
	}
	return b
}

func appendFrac(b []byte, v, digits int) []byte {
	b = append(b, '.')
	s := strconv.Itoa(v)
	for i := len(s); i < digits; i++ {
		b = append(b, '0')
	}
	return append(b, s...)
}

// TicketDetailDTO is the API representation (field order = Java TicketDetailDTO).
type TicketDetailDTO struct {
	ID              int64         `json:"id"`
	TicketID        int64         `json:"ticketId"`
	Name            string        `json:"name"`
	Description     *string       `json:"description"`
	StockInitial    int32         `json:"stockInitial"`
	StockAvailable  int32         `json:"stockAvailable"`
	IsStockPrepared bool          `json:"isStockPrepared"`
	PriceOriginal   int64         `json:"priceOriginal"`
	PriceFlash      int64         `json:"priceFlash"`
	SaleStartTime   LocalDateTime `json:"saleStartTime"`
	SaleEndTime     LocalDateTime `json:"saleEndTime"`
	Status          string        `json:"status"`
	SoldOut         bool          `json:"soldOut"`
	OnSale          bool          `json:"onSale"`
}

// ToDTO mirrors Java TicketMapper.toDTO(TicketDetail).
func ToDTO(d *TicketDetail, now time.Time) TicketDetailDTO {
	return TicketDetailDTO{
		ID:              d.ID,
		TicketID:        d.ActivityID,
		Name:            d.Name,
		Description:     d.Description,
		StockInitial:    d.StockInitial,
		StockAvailable:  d.StockAvailable,
		IsStockPrepared: d.IsStockPrepared,
		PriceOriginal:   d.PriceOriginal,
		PriceFlash:      d.PriceFlash,
		SaleStartTime:   LocalDateTime(d.SaleStartTime),
		SaleEndTime:     LocalDateTime(d.SaleEndTime),
		Status:          StatusName(d.Status),
		SoldOut:         d.IsSoldOut(),
		OnSale:          d.IsOnSale(now),
	}
}
