//! In-memory chat repository used by unit and feature tests. It mirrors the
//! MongoDB adapter's semantics (org scoping, ordering, soft delete, read marks).

use std::collections::HashMap;
use std::sync::RwLock;

use async_trait::async_trait;
use chrono::{DateTime, Utc};

use crate::features::chat::domain::entity::{Message, ReadState, Room};
use crate::features::chat::domain::repository::{ChatRepository, RepositoryError};

#[derive(Default)]
struct MemState {
    rooms: HashMap<String, Room>,
    messages: HashMap<String, Message>,
    reads: HashMap<String, ReadState>,
}

#[derive(Default)]
pub struct MemoryChatRepository {
    state: RwLock<MemState>,
}

impl MemoryChatRepository {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn room_count(&self) -> usize {
        self.state.read().unwrap().rooms.len()
    }

    pub fn message_count(&self) -> usize {
        self.state.read().unwrap().messages.len()
    }
}

#[async_trait]
impl ChatRepository for MemoryChatRepository {
    async fn ping(&self) -> Result<(), RepositoryError> {
        Ok(())
    }

    async fn insert_room(&self, room: &Room) -> Result<(), RepositoryError> {
        let mut guard = self.state.write().unwrap();
        if guard.rooms.contains_key(&room.id) {
            return Err(RepositoryError::Conflict);
        }
        if let Some(key) = &room.key {
            let duplicate = guard
                .rooms
                .values()
                .any(|r| r.org == room.org && r.key.as_deref() == Some(key.as_str()));
            if duplicate {
                return Err(RepositoryError::Conflict);
            }
        }
        guard.rooms.insert(room.id.clone(), room.clone());
        Ok(())
    }

    async fn find_room(&self, org: &str, id: &str) -> Result<Option<Room>, RepositoryError> {
        let guard = self.state.read().unwrap();
        Ok(guard.rooms.get(id).filter(|r| r.org == org).cloned())
    }

    async fn find_direct_room(
        &self,
        org: &str,
        key: &str,
    ) -> Result<Option<Room>, RepositoryError> {
        let guard = self.state.read().unwrap();
        Ok(guard
            .rooms
            .values()
            .find(|r| r.org == org && r.key.as_deref() == Some(key))
            .cloned())
    }

    async fn list_rooms(
        &self,
        org: &str,
        user_id: &str,
        limit: usize,
    ) -> Result<Vec<Room>, RepositoryError> {
        let guard = self.state.read().unwrap();
        let mut rows: Vec<Room> = guard
            .rooms
            .values()
            .filter(|r| r.org == org && r.has_member(user_id))
            .cloned()
            .collect();
        rows.sort_by(|a, b| b.upd.cmp(&a.upd).then_with(|| a.id.cmp(&b.id)));
        rows.truncate(limit);
        Ok(rows)
    }

    async fn list_rooms_with_unread(
        &self,
        org: &str,
        user_id: &str,
        limit: usize,
    ) -> Result<Vec<(Room, i64)>, RepositoryError> {
        let guard = self.state.read().unwrap();
        let mut rows: Vec<Room> = guard
            .rooms
            .values()
            .filter(|r| r.org == org && r.has_member(user_id))
            .cloned()
            .collect();
        rows.sort_by(|a, b| b.upd.cmp(&a.upd).then_with(|| a.id.cmp(&b.id)));
        rows.truncate(limit);
        let out = rows
            .into_iter()
            .map(|room| {
                let read_at = guard
                    .reads
                    .get(&ReadState::key(&room.id, user_id))
                    .filter(|r| r.org == org)
                    .map(|r| r.at);
                let unread = guard
                    .messages
                    .values()
                    .filter(|m| {
                        m.org == org
                            && m.room == room.id
                            && m.del.is_none()
                            && m.by != user_id
                            && read_at.map(|a| m.at > a).unwrap_or(true)
                    })
                    .count() as i64;
                (room, unread)
            })
            .collect();
        Ok(out)
    }

    async fn find_rooms(
        &self,
        org: &str,
        ids: &[String],
    ) -> Result<HashMap<String, Room>, RepositoryError> {
        let guard = self.state.read().unwrap();
        let mut out = HashMap::new();
        for id in ids {
            if let Some(room) = guard.rooms.get(id).filter(|r| r.org == org) {
                out.insert(id.clone(), room.clone());
            }
        }
        Ok(out)
    }

    async fn update_room(&self, room: &Room) -> Result<(), RepositoryError> {
        let mut guard = self.state.write().unwrap();
        match guard.rooms.get(&room.id) {
            Some(existing) if existing.org == room.org => {
                guard.rooms.insert(room.id.clone(), room.clone());
                Ok(())
            }
            _ => Err(RepositoryError::NotFound),
        }
    }

    async fn delete_room(&self, org: &str, id: &str) -> Result<(), RepositoryError> {
        let mut guard = self.state.write().unwrap();
        match guard.rooms.get(id) {
            Some(existing) if existing.org == org => {
                guard.rooms.remove(id);
                Ok(())
            }
            _ => Err(RepositoryError::NotFound),
        }
    }

    async fn insert_message(&self, msg: &Message) -> Result<(), RepositoryError> {
        let mut guard = self.state.write().unwrap();
        if guard.messages.contains_key(&msg.id) {
            return Err(RepositoryError::Conflict);
        }
        guard.messages.insert(msg.id.clone(), msg.clone());
        Ok(())
    }

    async fn find_message(&self, org: &str, id: &str) -> Result<Option<Message>, RepositoryError> {
        let guard = self.state.read().unwrap();
        Ok(guard.messages.get(id).filter(|m| m.org == org).cloned())
    }

    async fn find_messages(
        &self,
        org: &str,
        ids: &[String],
    ) -> Result<HashMap<String, Message>, RepositoryError> {
        let guard = self.state.read().unwrap();
        let mut out = HashMap::new();
        for id in ids {
            if let Some(message) = guard.messages.get(id).filter(|m| m.org == org) {
                out.insert(id.clone(), message.clone());
            }
        }
        Ok(out)
    }

    async fn list_messages(
        &self,
        org: &str,
        room_id: &str,
        before: Option<DateTime<Utc>>,
        limit: usize,
    ) -> Result<Vec<Message>, RepositoryError> {
        let guard = self.state.read().unwrap();
        let mut rows: Vec<Message> = guard
            .messages
            .values()
            .filter(|m| {
                m.org == org
                    && m.room == room_id
                    && m.del.is_none()
                    && before.map(|b| m.at < b).unwrap_or(true)
            })
            .cloned()
            .collect();
        rows.sort_by(|a, b| b.at.cmp(&a.at).then_with(|| b.id.cmp(&a.id)));
        rows.truncate(limit);
        Ok(rows)
    }

    async fn latest_message(
        &self,
        org: &str,
        room_id: &str,
    ) -> Result<Option<Message>, RepositoryError> {
        Ok(self
            .list_messages(org, room_id, None, 1)
            .await?
            .into_iter()
            .next())
    }

    async fn all_messages(
        &self,
        org: &str,
        room_id: &str,
    ) -> Result<Vec<Message>, RepositoryError> {
        let guard = self.state.read().unwrap();
        let mut rows: Vec<Message> = guard
            .messages
            .values()
            .filter(|m| m.org == org && m.room == room_id && m.del.is_none())
            .cloned()
            .collect();
        rows.sort_by(|a, b| a.at.cmp(&b.at).then_with(|| a.id.cmp(&b.id)));
        Ok(rows)
    }

    async fn soft_delete_message(
        &self,
        org: &str,
        id: &str,
        at: DateTime<Utc>,
    ) -> Result<(), RepositoryError> {
        let mut guard = self.state.write().unwrap();
        match guard.messages.get_mut(id) {
            Some(msg) if msg.org == org => {
                msg.del = Some(at);
                Ok(())
            }
            _ => Err(RepositoryError::NotFound),
        }
    }

    async fn mark_read(&self, state: &ReadState) -> Result<(), RepositoryError> {
        let mut guard = self.state.write().unwrap();
        guard.reads.insert(state.id.clone(), state.clone());
        Ok(())
    }

    async fn last_read(
        &self,
        org: &str,
        room_id: &str,
        user_id: &str,
    ) -> Result<Option<DateTime<Utc>>, RepositoryError> {
        let guard = self.state.read().unwrap();
        Ok(guard
            .reads
            .get(&ReadState::key(room_id, user_id))
            .filter(|r| r.org == org)
            .map(|r| r.at))
    }

    async fn count_unread(
        &self,
        org: &str,
        room_id: &str,
        user_id: &str,
        after: Option<DateTime<Utc>>,
    ) -> Result<i64, RepositoryError> {
        let guard = self.state.read().unwrap();
        let count = guard
            .messages
            .values()
            .filter(|m| {
                m.org == org
                    && m.room == room_id
                    && m.del.is_none()
                    && m.by != user_id
                    && after.map(|a| m.at > a).unwrap_or(true)
            })
            .count();
        Ok(count as i64)
    }

    async fn purge_room_data(&self, org: &str, room_id: &str) -> Result<(), RepositoryError> {
        let mut guard = self.state.write().unwrap();
        guard
            .messages
            .retain(|_, m| !(m.org == org && m.room == room_id));
        guard
            .reads
            .retain(|_, r| !(r.org == org && r.room == room_id));
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::features::chat::domain::entity::{Attachment, Member, RoomType};

    fn now() -> DateTime<Utc> {
        Utc::now()
    }

    fn room(id: &str, org: &str, key: Option<&str>, mem: &[&str]) -> Room {
        let ts = now();
        Room {
            id: id.into(),
            org: org.into(),
            room_type: if key.is_some() {
                RoomType::Direct
            } else {
                RoomType::Group
            },
            name: "Grup".into(),
            key: key.map(str::to_string),
            mem: mem
                .iter()
                .map(|id| Member {
                    id: (*id).into(),
                    name: "User".into(),
                    role: "user".into(),
                    pic: None,
                    at: ts,
                })
                .collect(),
            by: mem[0].into(),
            at: ts,
            upd: ts,
            last: None,
        }
    }

    fn msg(id: &str, org: &str, room: &str, by: &str, at: DateTime<Utc>) -> Message {
        Message {
            id: id.into(),
            org: org.into(),
            room: room.into(),
            by: by.into(),
            name: "User".into(),
            role: "user".into(),
            pic: None,
            text: "halo".into(),
            att: vec![Attachment {
                id: "a".into(),
                code: None,
                url: "https://x/a".into(),
                name: "a".into(),
                mime: "text/plain".into(),
                size: 1,
            }],
            at,
            del: None,
        }
    }

    #[tokio::test]
    async fn room_crud_scopes_org_and_direct_key() {
        let repo = MemoryChatRepository::new();
        let r1 = room("r1", "o1", Some("d:a:b"), &["a", "b"]);
        repo.insert_room(&r1).await.unwrap();
        assert!(matches!(
            repo.insert_room(&r1).await,
            Err(RepositoryError::Conflict)
        ));
        let dup_key = room("r2", "o1", Some("d:a:b"), &["a", "c"]);
        assert!(matches!(
            repo.insert_room(&dup_key).await,
            Err(RepositoryError::Conflict)
        ));
        // Same key in another org is allowed.
        repo.insert_room(&room("r3", "o2", Some("d:a:b"), &["a", "b"]))
            .await
            .unwrap();

        assert!(repo.find_room("o1", "r1").await.unwrap().is_some());
        assert!(repo.find_room("o2", "r1").await.unwrap().is_none());
        assert!(repo
            .find_direct_room("o1", "d:a:b")
            .await
            .unwrap()
            .is_some());
        let list = repo.list_rooms("o1", "a", 10).await.unwrap();
        assert_eq!(list.len(), 1);
        assert_eq!(list[0].id, "r1");

        let mut updated = r1.clone();
        updated.name = "Baru".into();
        repo.update_room(&updated).await.unwrap();
        assert_eq!(
            repo.find_room("o1", "r1").await.unwrap().unwrap().name,
            "Baru"
        );
        repo.delete_room("o1", "r1").await.unwrap();
        assert!(repo.find_room("o1", "r1").await.unwrap().is_none());
        assert!(matches!(
            repo.delete_room("o1", "missing").await,
            Err(RepositoryError::NotFound)
        ));
    }

    #[tokio::test]
    async fn messages_order_paginate_and_soft_delete() {
        let repo = MemoryChatRepository::new();
        let base = now();
        for i in 0..3 {
            let at = base + chrono::Duration::milliseconds(i);
            repo.insert_message(&msg(
                &format!("m{i}"),
                "o1",
                "r1",
                if i == 0 { "a" } else { "b" },
                at,
            ))
            .await
            .unwrap();
        }
        let latest = repo.list_messages("o1", "r1", None, 2).await.unwrap();
        assert_eq!(latest[0].id, "m2");
        assert_eq!(latest[1].id, "m1");
        let older = repo
            .list_messages(
                "o1",
                "r1",
                Some(base + chrono::Duration::milliseconds(1)),
                10,
            )
            .await
            .unwrap();
        assert_eq!(older.len(), 1);
        assert_eq!(older[0].id, "m0");

        repo.soft_delete_message("o1", "m2", base).await.unwrap();
        assert!(repo
            .find_message("o1", "m2")
            .await
            .unwrap()
            .unwrap()
            .del
            .is_some());
        assert_eq!(
            repo.latest_message("o1", "r1").await.unwrap().unwrap().id,
            "m1"
        );
        assert_eq!(
            repo.list_messages("o1", "r1", None, 10)
                .await
                .unwrap()
                .len(),
            2
        );
        assert!(matches!(
            repo.soft_delete_message("o1", "missing", base).await,
            Err(RepositoryError::NotFound)
        ));
    }

    #[tokio::test]
    async fn read_state_and_unread_count_per_user() {
        let repo = MemoryChatRepository::new();
        let base = now();
        repo.insert_message(&msg("m1", "o1", "r1", "a", base))
            .await
            .unwrap();
        repo.insert_message(&msg(
            "m2",
            "o1",
            "r1",
            "b",
            base + chrono::Duration::milliseconds(1),
        ))
        .await
        .unwrap();
        assert_eq!(repo.count_unread("o1", "r1", "b", None).await.unwrap(), 1);
        assert_eq!(repo.count_unread("o1", "r1", "a", None).await.unwrap(), 1);
        let read_at = base + chrono::Duration::milliseconds(2);
        repo.mark_read(&ReadState {
            id: ReadState::key("r1", "b"),
            org: "o1".into(),
            room: "r1".into(),
            by: "b".into(),
            at: read_at,
        })
        .await
        .unwrap();
        assert_eq!(
            repo.last_read("o1", "r1", "b").await.unwrap(),
            Some(read_at)
        );
        assert_eq!(
            repo.count_unread("o1", "r1", "b", Some(read_at))
                .await
                .unwrap(),
            0
        );
        assert_eq!(repo.last_read("o2", "r1", "b").await.unwrap(), None);

        repo.purge_room_data("o1", "r1").await.unwrap();
        assert_eq!(
            repo.list_messages("o1", "r1", None, 10)
                .await
                .unwrap()
                .len(),
            0
        );
        assert_eq!(repo.last_read("o1", "r1", "b").await.unwrap(), None);
    }
}
