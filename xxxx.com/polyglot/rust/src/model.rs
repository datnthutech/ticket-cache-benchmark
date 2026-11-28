//! Domain model + mapper (mirrors Java TicketDetail, TicketStatus, TicketMapper, TicketDetailDTO).

use chrono::NaiveDateTime;
use serde::{Deserialize, Serialize};

/// ticket_item row; `activity_id` is the owning ticket id.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct TicketDetail {
    pub id: i64,
    pub name: String,
    pub description: Option<String>,
    pub stock_initial: i32,
    pub stock_available: i32,
    pub is_stock_prepared: bool,
    pub price_original: i64,
    pub price_flash: i64,
    #[serde(with = "local_date_time")]
    pub sale_start_time: NaiveDateTime,
    #[serde(with = "local_date_time")]
    pub sale_end_time: NaiveDateTime,
    /// DB code: 0 INACTIVE, 1 ACTIVE, 2 CLOSED
    pub status: i32,
    pub activity_id: i64,
}

/// What L1 and Redis hold (Java TicketDetailCache): a missing entry is a cache MISS,
/// an entry with `data == None` is a cached "not found".
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct CacheValue {
    pub data: Option<TicketDetail>,
    /// epoch millis when cached
    pub version: i64,
}

const STATUS_ACTIVE: i32 = 1;

/// Java `TicketStatus.fromCode(code).name()`.
pub fn status_name(code: i32) -> &'static str {
    match code {
        0 => "INACTIVE",
        1 => "ACTIVE",
        2 => "CLOSED",
        _ => "UNKNOWN",
    }
}

impl TicketDetail {
    /// Java: stockAvailable == null || stockAvailable <= 0 (column is NOT NULL).
    pub fn is_sold_out(&self) -> bool {
        self.stock_available <= 0
    }

    /// ACTIVE, not sold out, start <= now < end.
    pub fn is_on_sale(&self, now: NaiveDateTime) -> bool {
        self.status == STATUS_ACTIVE
            && !self.is_sold_out()
            && now >= self.sale_start_time
            && now < self.sale_end_time
    }
}

/// API representation; field order = Java TicketDetailDTO. Borrows from the entity (no copies).
#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct TicketDetailDto<'a> {
    pub id: i64,
    pub ticket_id: i64,
    pub name: &'a str,
    pub description: Option<&'a str>,
    pub stock_initial: i32,
    pub stock_available: i32,
    pub is_stock_prepared: bool,
    pub price_original: i64,
    pub price_flash: i64,
    #[serde(with = "local_date_time")]
    pub sale_start_time: NaiveDateTime,
    #[serde(with = "local_date_time")]
    pub sale_end_time: NaiveDateTime,
    pub status: &'static str,
    pub sold_out: bool,
    pub on_sale: bool,
}

/// Java `TicketMapper.toDTO(TicketDetail)`.
pub fn to_dto(d: &TicketDetail, now: NaiveDateTime) -> TicketDetailDto<'_> {
    TicketDetailDto {
        id: d.id,
        ticket_id: d.activity_id,
        name: &d.name,
        description: d.description.as_deref(),
        stock_initial: d.stock_initial,
        stock_available: d.stock_available,
        is_stock_prepared: d.is_stock_prepared,
        price_original: d.price_original,
        price_flash: d.price_flash,
        sale_start_time: d.sale_start_time,
        sale_end_time: d.sale_end_time,
        status: status_name(d.status),
        sold_out: d.is_sold_out(),
        on_sale: d.is_on_sale(now),
    }
}

/// ISO-8601 local date-time without offset, like Java `LocalDateTime.toString()`:
/// seconds always present, fraction omitted when zero, otherwise 3, 6 or 9 digits (`%.f`).
pub mod local_date_time {
    use chrono::NaiveDateTime;
    use serde::{Deserialize, Deserializer, Serializer};

    pub const FORMAT: &str = "%Y-%m-%dT%H:%M:%S%.f";

    pub fn format(t: &NaiveDateTime) -> impl std::fmt::Display + '_ {
        t.format(FORMAT)
    }

    pub fn serialize<S: Serializer>(t: &NaiveDateTime, s: S) -> Result<S::Ok, S::Error> {
        s.collect_str(&format(t))
    }

    pub fn deserialize<'de, D: Deserializer<'de>>(d: D) -> Result<NaiveDateTime, D::Error> {
        let s = <std::borrow::Cow<'de, str>>::deserialize(d)?;
        NaiveDateTime::parse_from_str(&s, FORMAT).map_err(serde::de::Error::custom)
    }
}

#[cfg(test)]
pub(crate) mod tests {
    use super::*;
    use chrono::{NaiveDate, TimeDelta, Timelike};

    pub(crate) fn dt(y: i32, mo: u32, d: u32, h: u32, mi: u32, s: u32) -> NaiveDateTime {
        NaiveDate::from_ymd_opt(y, mo, d)
            .unwrap()
            .and_hms_opt(h, mi, s)
            .unwrap()
    }

    pub(crate) fn sale_start() -> NaiveDateTime {
        dt(2026, 11, 27, 6, 17, 6)
    }

    pub(crate) fn sale_end() -> NaiveDateTime {
        dt(2026, 12, 28, 6, 17, 6)
    }

    pub(crate) fn sample_detail() -> TicketDetail {
        TicketDetail {
            id: 1,
            name: "Ghế ngồi mềm điều hoà".into(),
            description: Some("SE1 - toa 5, ghế mềm".into()),
            stock_initial: 1000,
            stock_available: 1000,
            is_stock_prepared: true,
            price_original: 1_200_000,
            price_flash: 900_000,
            sale_start_time: sale_start(),
            sale_end_time: sale_end(),
            status: 1,
            activity_id: 1,
        }
    }

    #[test]
    fn status_name_maps_codes() {
        for (code, want) in [
            (0, "INACTIVE"),
            (1, "ACTIVE"),
            (2, "CLOSED"),
            (7, "UNKNOWN"),
            (-1, "UNKNOWN"),
        ] {
            assert_eq!(status_name(code), want, "code {code}");
        }
    }

    #[test]
    fn sold_out_when_stock_zero_or_negative() {
        for stock in [0, -1] {
            let d = TicketDetail {
                stock_available: stock,
                ..sample_detail()
            };
            assert!(d.is_sold_out(), "stock {stock}");
            assert!(to_dto(&d, sale_start()).sold_out, "dto stock {stock}");
        }
        assert!(!sample_detail().is_sold_out());
    }

    #[test]
    fn on_sale_window_and_conditions() {
        let d = sample_detail();
        assert!(d.is_on_sale(sale_start()), "now == start");
        assert!(!d.is_on_sale(sale_end()), "now == end");
        assert!(
            !d.is_on_sale(sale_start() - TimeDelta::nanoseconds(1)),
            "before start"
        );

        let inactive = TicketDetail {
            status: 0,
            ..sample_detail()
        };
        assert!(!inactive.is_on_sale(sale_start()), "INACTIVE");

        let empty = TicketDetail {
            stock_available: 0,
            ..sample_detail()
        };
        assert!(!empty.is_on_sale(sale_start()), "stock 0");
    }

    #[test]
    fn dto_json_shape() {
        let d = sample_detail();
        let json = serde_json::to_string(&to_dto(&d, sale_start())).unwrap();
        let want = concat!(
            r#"{"id":1,"ticketId":1,"name":"Ghế ngồi mềm điều hoà","description":"SE1 - toa 5, ghế mềm","#,
            r#""stockInitial":1000,"stockAvailable":1000,"isStockPrepared":true,"priceOriginal":1200000,"#,
            r#""priceFlash":900000,"saleStartTime":"2026-11-27T06:17:06","saleEndTime":"2026-12-28T06:17:06","#,
            r#""status":"ACTIVE","soldOut":false,"onSale":true}"#
        );
        assert_eq!(json, want);
    }

    #[test]
    fn local_date_time_format_like_java() {
        assert_eq!(
            local_date_time::format(&sale_start()).to_string(),
            "2026-11-27T06:17:06"
        );
        let micros = NaiveDate::from_ymd_opt(2026, 11, 28)
            .unwrap()
            .and_hms_nano_opt(13, 20, 34, 658_922_000)
            .unwrap();
        assert_eq!(
            local_date_time::format(&micros).to_string(),
            "2026-11-28T13:20:34.658922"
        );
        let millis = micros.with_nanosecond(100_000_000).unwrap();
        assert_eq!(
            local_date_time::format(&millis).to_string(),
            "2026-11-28T13:20:34.100"
        );
    }

    #[test]
    fn cache_value_json_round_trip() {
        let v = CacheValue {
            data: None,
            version: 42,
        };
        assert_eq!(
            serde_json::to_string(&v).unwrap(),
            r#"{"data":null,"version":42}"#
        );
        let full = CacheValue {
            data: Some(sample_detail()),
            version: 7,
        };
        let s = serde_json::to_string(&full).unwrap();
        assert!(
            s.contains(r#""saleStartTime":"2026-11-27T06:17:06""#),
            "{s}"
        );
        assert!(s.contains(r#""activityId":1"#), "{s}");
        assert_eq!(serde_json::from_str::<CacheValue>(&s).unwrap(), full);
    }
}
