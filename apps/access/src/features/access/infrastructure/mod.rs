//! Infrastructure adapters for the [`RoleRepository`](crate::features::access::application::RoleRepository)
//! port: PostgreSQL for production and an in-memory store for tests.

pub mod memory;
pub mod postgres;

pub use memory::MemoryRoleRepository;
pub use postgres::PostgresRoleRepository;
