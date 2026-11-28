//! Adapters for the service ports: moka (L1), fred/Redis (L2 + lock), sqlx/MySQL (repo).

pub mod l1;
pub mod lock;
pub mod mysql;
pub mod redis;
