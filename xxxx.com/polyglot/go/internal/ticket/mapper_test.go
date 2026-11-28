package ticket

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var (
	saleStart = time.Date(2026, 11, 27, 6, 17, 6, 0, time.Local)
	saleEnd   = time.Date(2026, 12, 28, 6, 17, 6, 0, time.Local)
)

func sampleDetail() *TicketDetail {
	desc := "SE1 - toa 5, ghế mềm"
	return &TicketDetail{
		ID:              1,
		Name:            "Ghế ngồi mềm điều hoà",
		Description:     &desc,
		StockInitial:    1000,
		StockAvailable:  1000,
		IsStockPrepared: true,
		PriceOriginal:   1200000,
		PriceFlash:      900000,
		SaleStartTime:   saleStart,
		SaleEndTime:     saleEnd,
		Status:          1,
		ActivityID:      1,
	}
}

func TestStatusName(t *testing.T) {
	cases := map[int]string{0: "INACTIVE", 1: "ACTIVE", 2: "CLOSED", 7: "UNKNOWN", -1: "UNKNOWN"}
	for code, want := range cases {
		if got := StatusName(code); got != want {
			t.Errorf("StatusName(%d) = %q, want %q", code, got, want)
		}
	}
}

func TestSoldOut(t *testing.T) {
	for _, stock := range []int32{0, -1} {
		d := sampleDetail()
		d.StockAvailable = stock
		if !d.IsSoldOut() {
			t.Errorf("stock %d: IsSoldOut = false, want true", stock)
		}
		if ToDTO(d, saleStart).SoldOut != true {
			t.Errorf("stock %d: dto.SoldOut = false", stock)
		}
	}
	if sampleDetail().IsSoldOut() {
		t.Error("stock 1000: IsSoldOut = true, want false")
	}
}

func TestOnSale(t *testing.T) {
	d := sampleDetail()
	if !d.IsOnSale(saleStart) {
		t.Error("now == start: want onSale true")
	}
	if d.IsOnSale(saleEnd) {
		t.Error("now == end: want onSale false")
	}
	if d.IsOnSale(saleStart.Add(-time.Nanosecond)) {
		t.Error("now before start: want onSale false")
	}

	inactive := sampleDetail()
	inactive.Status = 0
	if inactive.IsOnSale(saleStart) {
		t.Error("status INACTIVE: want onSale false")
	}

	empty := sampleDetail()
	empty.StockAvailable = 0
	if empty.IsOnSale(saleStart) {
		t.Error("stock 0: want onSale false")
	}
}

func TestToDTOJSONShape(t *testing.T) {
	dto := ToDTO(sampleDetail(), saleStart)
	b, err := json.Marshal(dto)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":1,"ticketId":1,"name":"Ghế ngồi mềm điều hoà","description":"SE1 - toa 5, ghế mềm",` +
		`"stockInitial":1000,"stockAvailable":1000,"isStockPrepared":true,"priceOriginal":1200000,` +
		`"priceFlash":900000,"saleStartTime":"2026-11-27T06:17:06","saleEndTime":"2026-12-28T06:17:06",` +
		`"status":"ACTIVE","soldOut":false,"onSale":true}`
	if string(b) != want {
		t.Errorf("json =\n%s\nwant\n%s", b, want)
	}
}

func TestFormatLocalDateTime(t *testing.T) {
	if got := FormatLocalDateTime(saleStart); got != "2026-11-27T06:17:06" {
		t.Errorf("no fraction: got %q", got)
	}
	withFrac := time.Date(2026, 11, 28, 13, 20, 34, 658922000, time.Local)
	got := FormatLocalDateTime(withFrac)
	if got != "2026-11-28T13:20:34.658922" {
		t.Errorf("fraction: got %q", got)
	}
	if strings.ContainsAny(got, "Z+") {
		t.Errorf("must not carry an offset: %q", got)
	}
}
