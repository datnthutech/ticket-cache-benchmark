use sqlx::Row;
use sqlx::mysql::{MySqlPool, MySqlPoolOptions};

use crate::model::TicketDetail;
use crate::ports::Repo;

pub const DEFAULT_DSN: &str = "mysql://root:root1234@localhost:3316/vetautet";
const MAX_CONNECTIONS: u32 = 20;

/// sqlx decodes DATETIME into `NaiveDateTime` as stored (wall time, no tz conversion),
/// matching Java `LocalDateTime`.
pub async fn connect(dsn: &str) -> anyhow::Result<MySqlPool> {
    Ok(MySqlPoolOptions::new()
        .max_connections(MAX_CONNECTIONS)
        .connect(dsn)
        .await?)
}

const SELECT_BY_ID: &str = "SELECT id,name,description,stock_initial,stock_available,is_stock_prepared,\
price_original,price_flash,sale_start_time,sale_end_time,status,activity_id FROM ticket_item WHERE id=?";

#[derive(Clone)]
pub struct MySqlRepo {
    pool: MySqlPool,
}

impl MySqlRepo {
    pub fn new(pool: MySqlPool) -> Self {
        Self { pool }
    }
}

impl Repo for MySqlRepo {
    async fn find_by_id(&self, id: i64) -> anyhow::Result<Option<TicketDetail>> {
        let Some(row) = sqlx::query(SELECT_BY_ID)
            .bind(id)
            .fetch_optional(&self.pool)
            .await?
        else {
            return Ok(None);
        };
        Ok(Some(TicketDetail {
            id: row.try_get("id")?,
            name: row.try_get("name")?,
            description: row.try_get("description")?,
            stock_initial: row.try_get("stock_initial")?,
            stock_available: row.try_get("stock_available")?,
            is_stock_prepared: row.try_get("is_stock_prepared")?,
            price_original: row.try_get("price_original")?,
            price_flash: row.try_get("price_flash")?,
            sale_start_time: row.try_get("sale_start_time")?,
            sale_end_time: row.try_get("sale_end_time")?,
            status: row.try_get("status")?,
            activity_id: row.try_get("activity_id")?,
        }))
    }
}
