//! Rust re-implementation of Java ticket detail V2 (GET /ticket/{ticketId}/detail-v2/{detailId}).

pub mod http;
pub mod infra;
pub mod metrics;
pub mod model;
pub mod ports;
pub mod service;
