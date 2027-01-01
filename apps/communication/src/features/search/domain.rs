//! Search domain types and the gateway port.

use async_trait::async_trait;
use chrono::{DateTime, Utc};
use serde::{Deserialize, Serialize};

/// Denormalized document indexed into Meilisearch. `id` is the entity UUID
/// (room id or message id), `room` links messages and rooms to a chat room,
/// and `members` carries the room member user ids for visibility filtering.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SearchDoc {
    pub id: String,
    pub org: String,
    /// `room` or `message`.
    pub kind: String,
    pub room: String,
    pub title: String,
    pub body: String,
    #[serde(default)]
    pub members: Vec<String>,
    #[serde(default)]
    pub sender_id: Option<String>,
    #[serde(default)]
    pub sender_name: Option<String>,
    pub at: DateTime<Utc>,
}

/// Search result returned to callers after gateway + repository checks.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SearchHit {
    pub id: String,
    pub kind: String,
    pub room: String,
    pub title: String,
    pub body: String,
    #[serde(default)]
    pub sender_id: Option<String>,
    #[serde(default)]
    pub sender_name: Option<String>,
    pub at: DateTime<Utc>,
}

impl From<SearchDoc> for SearchHit {
    fn from(doc: SearchDoc) -> Self {
        Self {
            id: doc.id,
            kind: doc.kind,
            room: doc.room,
            title: doc.title,
            body: doc.body,
            sender_id: doc.sender_id,
            sender_name: doc.sender_name,
            at: doc.at,
        }
    }
}

#[derive(Debug, thiserror::Error)]
pub enum SearchError {
    #[error("search backend unavailable: {0}")]
    Unavailable(String),
    #[error("search backend error: {0}")]
    Backend(String),
}

#[async_trait]
pub trait SearchGateway: Send + Sync {
    async fn ping(&self) -> Result<(), SearchError>;

    /// Insert or replace documents by `id`.
    async fn upsert_docs(&self, docs: &[SearchDoc]) -> Result<(), SearchError>;

    async fn delete_doc(&self, id: &str) -> Result<(), SearchError>;

    /// Remove every indexed document (room and messages) for a deleted room.
    async fn delete_room(&self, org: &str, room_id: &str) -> Result<(), SearchError>;

    /// Search documents in `org` visible to `user_id` (room member).
    async fn search(
        &self,
        org: &str,
        user_id: &str,
        query: &str,
        limit: usize,
    ) -> Result<Vec<SearchHit>, SearchError>;
}
