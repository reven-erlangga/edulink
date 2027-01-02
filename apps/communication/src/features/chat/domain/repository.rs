//! Repository port for the chat feature (repository pattern). The MongoDB
//! adapter is used in production/E2E and the in-memory adapter in unit and
//! feature tests.

use std::collections::HashMap;

use async_trait::async_trait;
use chrono::{DateTime, Utc};

use super::entity::{Message, ReadState, Room};

#[derive(Debug, thiserror::Error)]
pub enum RepositoryError {
    #[error("not found")]
    NotFound,
    #[error("conflict")]
    Conflict,
    #[error("repository backend error: {0}")]
    Backend(String),
}

#[async_trait]
pub trait ChatRepository: Send + Sync {
    async fn ping(&self) -> Result<(), RepositoryError>;

    async fn insert_room(&self, room: &Room) -> Result<(), RepositoryError>;
    async fn find_room(&self, org: &str, id: &str) -> Result<Option<Room>, RepositoryError>;
    async fn find_direct_room(&self, org: &str, key: &str)
        -> Result<Option<Room>, RepositoryError>;
    async fn list_rooms(
        &self,
        org: &str,
        user_id: &str,
        limit: usize,
    ) -> Result<Vec<Room>, RepositoryError>;
    /// List rooms with unread counts, resolved in batch (no per-room queries).
    async fn list_rooms_with_unread(
        &self,
        org: &str,
        user_id: &str,
        limit: usize,
    ) -> Result<Vec<(Room, i64)>, RepositoryError>;
    /// Fetch multiple rooms by id in one query (search verification).
    async fn find_rooms(
        &self,
        org: &str,
        ids: &[String],
    ) -> Result<HashMap<String, Room>, RepositoryError>;
    async fn update_room(&self, room: &Room) -> Result<(), RepositoryError>;
    async fn delete_room(&self, org: &str, id: &str) -> Result<(), RepositoryError>;

    async fn insert_message(&self, msg: &Message) -> Result<(), RepositoryError>;
    async fn find_message(&self, org: &str, id: &str) -> Result<Option<Message>, RepositoryError>;
    /// Fetch multiple messages by id in one query (search verification).
    async fn find_messages(
        &self,
        org: &str,
        ids: &[String],
    ) -> Result<HashMap<String, Message>, RepositoryError>;
    /// Newest-first page of non-deleted messages, optionally older than `before`.
    async fn list_messages(
        &self,
        org: &str,
        room_id: &str,
        before: Option<DateTime<Utc>>,
        limit: usize,
    ) -> Result<Vec<Message>, RepositoryError>;
    async fn latest_message(
        &self,
        org: &str,
        room_id: &str,
    ) -> Result<Option<Message>, RepositoryError>;
    /// All non-deleted messages in a room, oldest first (search reindexing).
    async fn all_messages(&self, org: &str, room_id: &str)
        -> Result<Vec<Message>, RepositoryError>;
    async fn soft_delete_message(
        &self,
        org: &str,
        id: &str,
        at: DateTime<Utc>,
    ) -> Result<(), RepositoryError>;

    async fn mark_read(&self, state: &ReadState) -> Result<(), RepositoryError>;
    async fn last_read(
        &self,
        org: &str,
        room_id: &str,
        user_id: &str,
    ) -> Result<Option<DateTime<Utc>>, RepositoryError>;
    /// Count non-deleted messages not sent by `user_id` newer than `after`.
    async fn count_unread(
        &self,
        org: &str,
        room_id: &str,
        user_id: &str,
        after: Option<DateTime<Utc>>,
    ) -> Result<i64, RepositoryError>;

    /// Remove messages and read markers for a deleted room.
    async fn purge_room_data(&self, org: &str, room_id: &str) -> Result<(), RepositoryError>;
}
