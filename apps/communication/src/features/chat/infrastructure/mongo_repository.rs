//! MongoDB chat repository (repository pattern, document/NoSQL store).
//!
//! Collections and documents deliberately use one-syllable names:
//! - `room`: `_id`, `org`, `type`, `name`, `key`, `mem`, `by`, `at`, `upd`, `last`
//! - `msg`:  `_id`, `org`, `room`, `by`, `name`, `role`, `pic`, `text`, `att`, `at`, `del`
//! - `read`: `_id`, `org`, `room`, `by`, `at`

use std::collections::HashMap;

use async_trait::async_trait;
use chrono::{DateTime, Utc};
use futures_util::TryStreamExt;
use mongodb::bson::{doc, Bson};
use mongodb::error::{Error as MongoError, ErrorKind, WriteFailure};
use mongodb::options::{ClientOptions, IndexOptions};
use mongodb::{Client, Collection, Database, IndexModel};
use serde::{Deserialize, Serialize};

use crate::features::chat::domain::entity::{
    Attachment, LastMessage, Member, Message, ReadState, Room, RoomType,
};
use crate::features::chat::domain::repository::{ChatRepository, RepositoryError};

pub struct MongoChatRepository {
    client: Client,
    db: Database,
    rooms: Collection<RoomDoc>,
    msgs: Collection<MessageDoc>,
    reads: Collection<ReadDoc>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
struct MemberDoc {
    id: String,
    name: String,
    role: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pic: Option<String>,
    at: bson::DateTime,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
struct LastDoc {
    id: String,
    by: String,
    name: String,
    text: String,
    at: bson::DateTime,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
struct RoomDoc {
    #[serde(rename = "_id")]
    id: String,
    org: String,
    #[serde(rename = "type")]
    room_type: String,
    name: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    key: Option<String>,
    mem: Vec<MemberDoc>,
    by: String,
    at: bson::DateTime,
    upd: bson::DateTime,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    last: Option<LastDoc>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
struct AttDoc {
    id: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    code: Option<String>,
    url: String,
    name: String,
    mime: String,
    size: i64,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
struct MessageDoc {
    #[serde(rename = "_id")]
    id: String,
    org: String,
    room: String,
    by: String,
    name: String,
    role: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pic: Option<String>,
    text: String,
    #[serde(default)]
    att: Vec<AttDoc>,
    at: bson::DateTime,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    del: Option<bson::DateTime>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
struct ReadDoc {
    #[serde(rename = "_id")]
    id: String,
    org: String,
    room: String,
    by: String,
    at: bson::DateTime,
}

fn to_bson_dt(ts: DateTime<Utc>) -> bson::DateTime {
    bson::DateTime::from_millis(ts.timestamp_millis())
}

fn from_bson_dt(dt: bson::DateTime) -> DateTime<Utc> {
    DateTime::<Utc>::from_timestamp_millis(dt.timestamp_millis()).unwrap_or_else(Utc::now)
}

fn backend(err: MongoError) -> RepositoryError {
    RepositoryError::Backend(err.to_string())
}

fn is_duplicate_key(err: &MongoError) -> bool {
    match err.kind.as_ref() {
        ErrorKind::Write(WriteFailure::WriteError(e)) => e.code == 11000,
        ErrorKind::Command(e) => e.code == 11000,
        _ => err.to_string().contains("E11000"),
    }
}

fn room_to_doc(room: &Room) -> RoomDoc {
    RoomDoc {
        id: room.id.clone(),
        org: room.org.clone(),
        room_type: room.room_type.as_str().to_string(),
        name: room.name.clone(),
        key: room.key.clone(),
        mem: room
            .mem
            .iter()
            .map(|m| MemberDoc {
                id: m.id.clone(),
                name: m.name.clone(),
                role: m.role.clone(),
                pic: m.pic.clone(),
                at: to_bson_dt(m.at),
            })
            .collect(),
        by: room.by.clone(),
        at: to_bson_dt(room.at),
        upd: to_bson_dt(room.upd),
        last: room.last.as_ref().map(|l| LastDoc {
            id: l.id.clone(),
            by: l.by.clone(),
            name: l.name.clone(),
            text: l.text.clone(),
            at: to_bson_dt(l.at),
        }),
    }
}

fn room_from_doc(doc: RoomDoc) -> Result<Room, RepositoryError> {
    let room_type = RoomType::parse(&doc.room_type)
        .ok_or_else(|| RepositoryError::Backend(format!("unknown room type {}", doc.room_type)))?;
    Ok(Room {
        id: doc.id,
        org: doc.org,
        room_type,
        name: doc.name,
        key: doc.key,
        mem: doc
            .mem
            .into_iter()
            .map(|m| Member {
                id: m.id,
                name: m.name,
                role: m.role,
                pic: m.pic,
                at: from_bson_dt(m.at),
            })
            .collect(),
        by: doc.by,
        at: from_bson_dt(doc.at),
        upd: from_bson_dt(doc.upd),
        last: doc.last.map(|l| LastMessage {
            id: l.id,
            by: l.by,
            name: l.name,
            text: l.text,
            at: from_bson_dt(l.at),
        }),
    })
}

fn message_to_doc(msg: &Message) -> MessageDoc {
    MessageDoc {
        id: msg.id.clone(),
        org: msg.org.clone(),
        room: msg.room.clone(),
        by: msg.by.clone(),
        name: msg.name.clone(),
        role: msg.role.clone(),
        pic: msg.pic.clone(),
        text: msg.text.clone(),
        att: msg
            .att
            .iter()
            .map(|a| AttDoc {
                id: a.id.clone(),
                code: a.code.clone(),
                url: a.url.clone(),
                name: a.name.clone(),
                mime: a.mime.clone(),
                size: a.size,
            })
            .collect(),
        at: to_bson_dt(msg.at),
        del: msg.del.map(to_bson_dt),
    }
}

fn message_from_doc(doc: MessageDoc) -> Message {
    Message {
        id: doc.id,
        org: doc.org,
        room: doc.room,
        by: doc.by,
        name: doc.name,
        role: doc.role,
        pic: doc.pic,
        text: doc.text,
        att: doc
            .att
            .into_iter()
            .map(|a| Attachment {
                id: a.id,
                code: a.code,
                url: a.url,
                name: a.name,
                mime: a.mime,
                size: a.size,
            })
            .collect(),
        at: from_bson_dt(doc.at),
        del: doc.del.map(from_bson_dt),
    }
}

impl MongoChatRepository {
    pub async fn connect(
        uri: &str,
        db_name: &str,
        max_pool_size: u32,
    ) -> Result<Self, RepositoryError> {
        let mut opts = ClientOptions::parse(uri)
            .await
            .map_err(|e| RepositoryError::Backend(format!("parse mongo uri: {e}")))?;
        opts.max_pool_size = Some(max_pool_size);
        let client = Client::with_options(opts)
            .map_err(|e| RepositoryError::Backend(format!("connect mongo: {e}")))?;
        let db = client.database(db_name);
        db.run_command(doc! { "ping": 1 })
            .await
            .map_err(|e| RepositoryError::Backend(format!("ping mongo: {e}")))?;
        let repo = Self {
            rooms: db.collection("room"),
            msgs: db.collection("msg"),
            reads: db.collection("read"),
            client,
            db,
        };
        repo.ensure_indexes().await?;
        Ok(repo)
    }

    pub fn database(&self) -> &Database {
        &self.db
    }

    pub fn client(&self) -> &Client {
        &self.client
    }

    async fn ensure_indexes(&self) -> Result<(), RepositoryError> {
        let room_key = IndexModel::builder()
            .keys(doc! { "org": 1, "key": 1 })
            .options(
                IndexOptions::builder()
                    .name(Some("uniq_room_key".to_string()))
                    .unique(true)
                    .partial_filter_expression(doc! { "key": { "$type": "string" } })
                    .build(),
            )
            .build();
        let room_member = IndexModel::builder()
            .keys(doc! { "org": 1, "mem.id": 1, "upd": -1 })
            .options(
                IndexOptions::builder()
                    .name(Some("room_member".to_string()))
                    .build(),
            )
            .build();
        self.rooms
            .create_indexes(vec![room_key, room_member])
            .await
            .map_err(backend)?;
        self.msgs
            .create_indexes(vec![
                IndexModel::builder()
                    .keys(doc! { "org": 1, "room": 1, "at": -1 })
                    .options(
                        IndexOptions::builder()
                            .name(Some("msg_room_time".to_string()))
                            .build(),
                    )
                    .build(),
                IndexModel::builder()
                    .keys(doc! { "org": 1, "by": 1 })
                    .options(
                        IndexOptions::builder()
                            .name(Some("msg_sender".to_string()))
                            .build(),
                    )
                    .build(),
                IndexModel::builder()
                    .keys(doc! { "org": 1, "room": 1, "by": 1, "at": -1 })
                    .options(
                        IndexOptions::builder()
                            .name(Some("msg_unread".to_string()))
                            .build(),
                    )
                    .build(),
            ])
            .await
            .map_err(backend)?;
        self.reads
            .create_indexes(vec![
                IndexModel::builder()
                    .keys(doc! { "org": 1, "room": 1, "by": 1 })
                    .options(
                        IndexOptions::builder()
                            .name(Some("uniq_read".to_string()))
                            .unique(true)
                            .build(),
                    )
                    .build(),
                IndexModel::builder()
                    .keys(doc! { "org": 1, "by": 1, "room": 1 })
                    .options(
                        IndexOptions::builder()
                            .name(Some("read_user".to_string()))
                            .build(),
                    )
                    .build(),
            ])
            .await
            .map_err(backend)?;
        Ok(())
    }
}

#[async_trait]
impl ChatRepository for MongoChatRepository {
    async fn ping(&self) -> Result<(), RepositoryError> {
        self.db
            .run_command(doc! { "ping": 1 })
            .await
            .map_err(backend)?;
        Ok(())
    }

    async fn insert_room(&self, room: &Room) -> Result<(), RepositoryError> {
        self.rooms
            .insert_one(room_to_doc(room))
            .await
            .map_err(|e| {
                if is_duplicate_key(&e) {
                    RepositoryError::Conflict
                } else {
                    backend(e)
                }
            })?;
        Ok(())
    }

    async fn find_room(&self, org: &str, id: &str) -> Result<Option<Room>, RepositoryError> {
        let doc = self
            .rooms
            .find_one(doc! { "_id": id, "org": org })
            .await
            .map_err(backend)?;
        doc.map(room_from_doc).transpose()
    }

    async fn find_direct_room(
        &self,
        org: &str,
        key: &str,
    ) -> Result<Option<Room>, RepositoryError> {
        let doc = self
            .rooms
            .find_one(doc! { "org": org, "key": key })
            .await
            .map_err(backend)?;
        doc.map(room_from_doc).transpose()
    }

    async fn list_rooms(
        &self,
        org: &str,
        user_id: &str,
        limit: usize,
    ) -> Result<Vec<Room>, RepositoryError> {
        let cursor = self
            .rooms
            .find(doc! { "org": org, "mem.id": user_id })
            .sort(doc! { "upd": -1, "_id": 1 })
            .limit(limit as i64)
            .await
            .map_err(backend)?;
        let docs: Vec<RoomDoc> = cursor.try_collect().await.map_err(backend)?;
        docs.into_iter().map(room_from_doc).collect()
    }

    async fn list_rooms_with_unread(
        &self,
        org: &str,
        user_id: &str,
        limit: usize,
    ) -> Result<Vec<(Room, i64)>, RepositoryError> {
        let rooms = self.list_rooms(org, user_id, limit).await?;
        if rooms.is_empty() {
            return Ok(Vec::new());
        }
        let room_ids: Vec<Bson> = rooms
            .iter()
            .map(|room| Bson::String(room.id.clone()))
            .collect();
        let read_cursor = self
            .reads
            .find(doc! {
                "org": org,
                "by": user_id,
                "room": { "$in": Bson::Array(room_ids.clone()) },
            })
            .await
            .map_err(backend)?;
        let reads: Vec<ReadDoc> = read_cursor.try_collect().await.map_err(backend)?;
        let mut read_map: HashMap<String, DateTime<Utc>> = HashMap::new();
        for read in reads {
            read_map.insert(read.room, from_bson_dt(read.at));
        }

        let mut conditions: Vec<Bson> = Vec::with_capacity(rooms.len());
        for room in &rooms {
            let condition = match read_map.get(&room.id) {
                Some(at) => doc! { "room": &room.id, "at": { "$gt": to_bson_dt(*at) } },
                None => doc! { "room": &room.id },
            };
            conditions.push(Bson::Document(condition));
        }
        let pipeline = vec![
            doc! {
                "$match": {
                    "org": org,
                    "del": null,
                    "by": { "$ne": user_id },
                    "$or": Bson::Array(conditions),
                },
            },
            doc! { "$group": { "_id": "$room", "count": { "$sum": 1 } } },
        ];
        let mut cursor = self.msgs.aggregate(pipeline).await.map_err(backend)?;
        let mut counts: HashMap<String, i64> = HashMap::new();
        while let Some(doc) = cursor.try_next().await.map_err(backend)? {
            let room = doc.get_str("_id").unwrap_or_default().to_string();
            if room.is_empty() {
                continue;
            }
            let count = match doc.get("count") {
                Some(Bson::Int32(v)) => i64::from(*v),
                Some(Bson::Int64(v)) => *v,
                Some(Bson::Double(v)) => *v as i64,
                _ => 0,
            };
            counts.insert(room, count);
        }
        Ok(rooms
            .into_iter()
            .map(|room| {
                let unread = counts.get(&room.id).copied().unwrap_or(0);
                (room, unread)
            })
            .collect())
    }

    async fn find_rooms(
        &self,
        org: &str,
        ids: &[String],
    ) -> Result<HashMap<String, Room>, RepositoryError> {
        if ids.is_empty() {
            return Ok(HashMap::new());
        }
        let id_values: Vec<Bson> = ids.iter().map(|id| Bson::String(id.clone())).collect();
        let cursor = self
            .rooms
            .find(doc! { "org": org, "_id": { "$in": Bson::Array(id_values) } })
            .await
            .map_err(backend)?;
        let docs: Vec<RoomDoc> = cursor.try_collect().await.map_err(backend)?;
        let mut out = HashMap::with_capacity(docs.len());
        for doc in docs {
            let room = room_from_doc(doc)?;
            out.insert(room.id.clone(), room);
        }
        Ok(out)
    }

    async fn update_room(&self, room: &Room) -> Result<(), RepositoryError> {
        let result = self
            .rooms
            .replace_one(
                doc! { "_id": &room.id, "org": &room.org },
                room_to_doc(room),
            )
            .await
            .map_err(backend)?;
        if result.matched_count == 0 {
            return Err(RepositoryError::NotFound);
        }
        Ok(())
    }

    async fn delete_room(&self, org: &str, id: &str) -> Result<(), RepositoryError> {
        let result = self
            .rooms
            .delete_one(doc! { "_id": id, "org": org })
            .await
            .map_err(backend)?;
        if result.deleted_count == 0 {
            return Err(RepositoryError::NotFound);
        }
        Ok(())
    }

    async fn insert_message(&self, msg: &Message) -> Result<(), RepositoryError> {
        self.msgs
            .insert_one(message_to_doc(msg))
            .await
            .map_err(|e| {
                if is_duplicate_key(&e) {
                    RepositoryError::Conflict
                } else {
                    backend(e)
                }
            })?;
        Ok(())
    }

    async fn find_message(&self, org: &str, id: &str) -> Result<Option<Message>, RepositoryError> {
        let doc = self
            .msgs
            .find_one(doc! { "_id": id, "org": org })
            .await
            .map_err(backend)?;
        Ok(doc.map(message_from_doc))
    }

    async fn find_messages(
        &self,
        org: &str,
        ids: &[String],
    ) -> Result<HashMap<String, Message>, RepositoryError> {
        if ids.is_empty() {
            return Ok(HashMap::new());
        }
        let id_values: Vec<Bson> = ids.iter().map(|id| Bson::String(id.clone())).collect();
        let cursor = self
            .msgs
            .find(doc! { "org": org, "_id": { "$in": Bson::Array(id_values) } })
            .await
            .map_err(backend)?;
        let docs: Vec<MessageDoc> = cursor.try_collect().await.map_err(backend)?;
        let mut out = HashMap::with_capacity(docs.len());
        for doc in docs {
            let message = message_from_doc(doc);
            out.insert(message.id.clone(), message);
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
        let mut filter = doc! { "org": org, "room": room_id, "del": null };
        if let Some(before) = before {
            filter.insert("at", doc! { "$lt": to_bson_dt(before) });
        }
        let cursor = self
            .msgs
            .find(filter)
            .sort(doc! { "at": -1, "_id": -1 })
            .limit(limit as i64)
            .await
            .map_err(backend)?;
        let docs: Vec<MessageDoc> = cursor.try_collect().await.map_err(backend)?;
        Ok(docs.into_iter().map(message_from_doc).collect())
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
        let cursor = self
            .msgs
            .find(doc! { "org": org, "room": room_id, "del": null })
            .sort(doc! { "at": 1, "_id": 1 })
            .await
            .map_err(backend)?;
        let docs: Vec<MessageDoc> = cursor.try_collect().await.map_err(backend)?;
        Ok(docs.into_iter().map(message_from_doc).collect())
    }

    async fn soft_delete_message(
        &self,
        org: &str,
        id: &str,
        at: DateTime<Utc>,
    ) -> Result<(), RepositoryError> {
        let result = self
            .msgs
            .update_one(
                doc! { "_id": id, "org": org },
                doc! { "$set": { "del": to_bson_dt(at) } },
            )
            .await
            .map_err(backend)?;
        if result.matched_count == 0 {
            return Err(RepositoryError::NotFound);
        }
        Ok(())
    }

    async fn mark_read(&self, state: &ReadState) -> Result<(), RepositoryError> {
        let doc = ReadDoc {
            id: state.id.clone(),
            org: state.org.clone(),
            room: state.room.clone(),
            by: state.by.clone(),
            at: to_bson_dt(state.at),
        };
        self.reads
            .replace_one(doc! { "_id": &state.id }, doc)
            .upsert(true)
            .await
            .map_err(backend)?;
        Ok(())
    }

    async fn last_read(
        &self,
        org: &str,
        room_id: &str,
        user_id: &str,
    ) -> Result<Option<DateTime<Utc>>, RepositoryError> {
        let doc = self
            .reads
            .find_one(doc! { "_id": ReadState::key(room_id, user_id), "org": org })
            .await
            .map_err(backend)?;
        Ok(doc.map(|r| from_bson_dt(r.at)))
    }

    async fn count_unread(
        &self,
        org: &str,
        room_id: &str,
        user_id: &str,
        after: Option<DateTime<Utc>>,
    ) -> Result<i64, RepositoryError> {
        let mut filter = doc! {
            "org": org,
            "room": room_id,
            "del": null,
            "by": { "$ne": user_id },
        };
        if let Some(after) = after {
            filter.insert("at", doc! { "$gt": to_bson_dt(after) });
        }
        let count = self.msgs.count_documents(filter).await.map_err(backend)?;
        Ok(count as i64)
    }

    async fn purge_room_data(&self, org: &str, room_id: &str) -> Result<(), RepositoryError> {
        self.msgs
            .delete_many(doc! { "org": org, "room": room_id })
            .await
            .map_err(backend)?;
        self.reads
            .delete_many(doc! { "org": org, "room": room_id })
            .await
            .map_err(backend)?;
        Ok(())
    }
}
