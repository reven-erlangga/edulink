//! Global search feature backed by Meilisearch (production/E2E) and an
//! in-memory adapter (unit/feature tests). Rooms and messages are indexed with
//! their organization and member ids so every query is tenant- and
//! membership-scoped.

pub mod domain;
pub mod meili;
pub mod memory;

pub use domain::{SearchDoc, SearchError, SearchGateway, SearchHit};
pub use meili::{DisabledSearchGateway, MeiliSearchGateway};
pub use memory::MemorySearchGateway;
