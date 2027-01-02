//! Chat application service: orchestrates rooms, membership, messages, read
//! markers, and validation through the `ChatRepository` port. All limits come
//! from `ChatPolicy` (config/env), never from hardcoded constants here.

use std::collections::HashSet;
use std::sync::{Arc, Mutex};

use chrono::{DateTime, Duration, Utc};
use uuid::Uuid;

use crate::auth::AuthUser;
use crate::config::{ChatConfig, SearchConfig};
use crate::error::AppError;
use crate::features::chat::domain::entity::{
    direct_key, Attachment, Member, Message, ReadState, Room, RoomType,
};
use crate::features::chat::domain::repository::ChatRepository;
use crate::features::search::{SearchDoc, SearchError, SearchGateway, SearchHit};
use crate::integration::asset::{AssetError, AssetGateway, AssetInfo};

/// Monotonic millisecond clock. MongoDB timestamps store milliseconds, so
/// advancing on equal timestamps keeps message ordering and cursors stable.
#[derive(Clone)]
pub struct Clock {
    state: Arc<Mutex<ClockState>>,
}

struct ClockState {
    last: DateTime<Utc>,
    fixed: bool,
}

impl Clock {
    pub fn system() -> Self {
        Self {
            state: Arc::new(Mutex::new(ClockState {
                last: Utc::now() - Duration::milliseconds(1),
                fixed: false,
            })),
        }
    }

    pub fn fixed(start: DateTime<Utc>) -> Self {
        Self {
            state: Arc::new(Mutex::new(ClockState {
                last: start - Duration::milliseconds(1),
                fixed: true,
            })),
        }
    }

    pub fn next(&self) -> DateTime<Utc> {
        let mut guard = self
            .state
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner());
        let candidate = if guard.fixed {
            guard.last + Duration::milliseconds(1)
        } else {
            let now = Utc::now();
            if now <= guard.last {
                guard.last + Duration::milliseconds(1)
            } else {
                now
            }
        };
        guard.last = candidate;
        candidate
    }
}

#[derive(Debug, Clone)]
pub struct ChatPolicy {
    pub max_text_len: usize,
    pub max_attachments: usize,
    pub max_attachment_bytes: i64,
    pub max_members: usize,
    pub max_rooms: usize,
    pub max_name_len: usize,
    pub page_default: usize,
    pub page_max: usize,
}

impl From<&ChatConfig> for ChatPolicy {
    fn from(cfg: &ChatConfig) -> Self {
        Self {
            max_text_len: cfg.max_text_len,
            max_attachments: cfg.max_attachments,
            max_attachment_bytes: cfg.max_attachment_bytes,
            max_members: cfg.max_members,
            max_rooms: cfg.max_rooms,
            max_name_len: cfg.max_name_len,
            page_default: cfg.page_default,
            page_max: cfg.page_max,
        }
    }
}

#[derive(Debug, Clone)]
pub struct RoomView {
    pub room: Room,
    pub unread: i64,
}

#[derive(Debug, Clone)]
pub struct MessagePage {
    pub items: Vec<Message>,
    pub next_before: Option<DateTime<Utc>>,
}

#[derive(Debug, Clone)]
pub struct AttachmentInput {
    /// Asset code returned by the asset upload endpoint. When present the
    /// asset metadata is resolved over gRPC and overrides url/name/mime/size.
    pub code: Option<String>,
    pub url: String,
    pub name: String,
    pub mime: String,
    pub size: i64,
}

#[derive(Debug, Clone)]
pub struct MemberInput {
    pub id: String,
    pub name: Option<String>,
}

pub struct ChatService {
    repo: Arc<dyn ChatRepository>,
    asset: Arc<dyn AssetGateway>,
    search: Arc<dyn SearchGateway>,
    policy: ChatPolicy,
    search_default: usize,
    search_max: usize,
    clock: Clock,
}

impl ChatService {
    pub fn new(
        repo: Arc<dyn ChatRepository>,
        asset: Arc<dyn AssetGateway>,
        search: Arc<dyn SearchGateway>,
        cfg: &ChatConfig,
        search_cfg: &SearchConfig,
    ) -> Self {
        Self {
            repo,
            asset,
            search,
            policy: ChatPolicy::from(cfg),
            search_default: search_cfg.page_default,
            search_max: search_cfg.page_max,
            clock: Clock::system(),
        }
    }

    pub fn with_clock(mut self, clock: Clock) -> Self {
        self.clock = clock;
        self
    }

    pub fn policy(&self) -> &ChatPolicy {
        &self.policy
    }

    pub async fn health(&self) -> Result<(), AppError> {
        self.repo.ping().await.map_err(AppError::from)
    }

    /// Create or return the existing 1:1 direct room for two users.
    pub async fn create_direct_room(
        &self,
        auth: &AuthUser,
        other_id: &str,
        other_name: Option<&str>,
    ) -> Result<(RoomView, bool), AppError> {
        let other_id = validate_uuid(other_id, "user_id")?;
        if other_id == auth.user_id {
            return Err(AppError::validation(
                "tidak dapat membuat ruang dengan diri sendiri",
            ));
        }
        let key = direct_key(&auth.user_id, &other_id);
        if let Some(existing) = self.repo.find_direct_room(&auth.org_id, &key).await? {
            return Ok((self.room_view(existing, &auth.user_id).await?, false));
        }
        self.ensure_room_quota(&auth.org_id, &auth.user_id).await?;
        let now = self.clock.next();
        let other = Member {
            id: other_id.clone(),
            name: clean_name(other_name.unwrap_or("Pengguna"), self.policy.max_name_len),
            role: "user".to_string(),
            pic: None,
            at: now,
        };
        let room = Room {
            id: Uuid::new_v4().to_string(),
            org: auth.org_id.clone(),
            room_type: RoomType::Direct,
            name: String::new(),
            key: Some(key.clone()),
            mem: vec![member_from_auth(auth, now), other],
            by: auth.user_id.clone(),
            at: now,
            upd: now,
            last: None,
        };
        match self.repo.insert_room(&room).await {
            Ok(()) => {
                self.index_room(&room).await;
                Ok((self.room_view(room, &auth.user_id).await?, true))
            }
            Err(crate::features::chat::domain::repository::RepositoryError::Conflict) => {
                // Concurrent create: another request inserted the direct room.
                let existing = self
                    .repo
                    .find_direct_room(&auth.org_id, &key)
                    .await?
                    .ok_or_else(|| AppError::Internal("direct room conflict".into()))?;
                Ok((self.room_view(existing, &auth.user_id).await?, false))
            }
            Err(err) => Err(err.into()),
        }
    }

    pub async fn create_group_room(
        &self,
        auth: &AuthUser,
        name: &str,
        members: &[MemberInput],
    ) -> Result<RoomView, AppError> {
        let name = name.trim();
        if name.is_empty() {
            return Err(AppError::validation("nama grup wajib diisi"));
        }
        if name.chars().count() > self.policy.max_name_len {
            return Err(AppError::validation(format!(
                "nama grup maksimal {} karakter",
                self.policy.max_name_len
            )));
        }
        if members.is_empty() {
            return Err(AppError::validation(
                "grup membutuhkan minimal satu anggota lain",
            ));
        }
        let now = self.clock.next();
        let mut mem = vec![member_from_auth(auth, now)];
        self.append_members(&mut mem, members, now)?;
        if mem.len() < 2 {
            return Err(AppError::validation(
                "grup membutuhkan minimal satu anggota lain",
            ));
        }
        if mem.len() > self.policy.max_members {
            return Err(AppError::validation(format!(
                "anggota grup maksimal {} orang",
                self.policy.max_members
            )));
        }
        self.ensure_room_quota(&auth.org_id, &auth.user_id).await?;
        let room = Room {
            id: Uuid::new_v4().to_string(),
            org: auth.org_id.clone(),
            room_type: RoomType::Group,
            name: name.to_string(),
            key: None,
            mem,
            by: auth.user_id.clone(),
            at: now,
            upd: now,
            last: None,
        };
        self.repo.insert_room(&room).await?;
        self.index_room(&room).await;
        self.room_view(room, &auth.user_id).await
    }

    pub async fn list_rooms(
        &self,
        auth: &AuthUser,
        limit: Option<usize>,
    ) -> Result<Vec<RoomView>, AppError> {
        let limit = self.resolve_limit(limit, self.policy.max_rooms);
        let rows = self
            .repo
            .list_rooms_with_unread(&auth.org_id, &auth.user_id, limit)
            .await?;
        Ok(rows
            .into_iter()
            .map(|(room, unread)| RoomView { room, unread })
            .collect())
    }

    pub async fn get_room(&self, auth: &AuthUser, room_id: &str) -> Result<RoomView, AppError> {
        let room = self.room_for_member(auth, room_id).await?;
        self.room_view(room, &auth.user_id).await
    }

    pub async fn add_members(
        &self,
        auth: &AuthUser,
        room_id: &str,
        members: &[MemberInput],
    ) -> Result<RoomView, AppError> {
        let room_id = validate_uuid(room_id, "room_id")?;
        let mut room = self.room_for_member(auth, &room_id).await?;
        if room.room_type != RoomType::Group {
            return Err(AppError::validation(
                "anggota hanya dapat ditambahkan ke ruang grup",
            ));
        }
        if !room.is_owner(&auth.user_id) {
            return Err(AppError::forbidden(
                "hanya pembuat grup yang dapat menambah anggota",
            ));
        }
        let now = self.clock.next();
        let before = room.mem.len();
        self.append_members(&mut room.mem, members, now)?;
        if room.mem.len() > self.policy.max_members {
            return Err(AppError::validation(format!(
                "anggota grup maksimal {} orang",
                self.policy.max_members
            )));
        }
        if room.mem.len() == before {
            return self.room_view(room, &auth.user_id).await;
        }
        room.upd = now;
        self.repo.update_room(&room).await?;
        self.reindex_room(&room).await;
        self.room_view(room, &auth.user_id).await
    }

    /// Remove a member or leave a group. The room is deleted when its last
    /// member leaves; group ownership transfers to the next member.
    pub async fn remove_member(
        &self,
        auth: &AuthUser,
        room_id: &str,
        target_id: &str,
    ) -> Result<(), AppError> {
        let room_id = validate_uuid(room_id, "room_id")?;
        let target_id = validate_uuid(target_id, "user_id")?;
        let mut room = self.room_for_member(auth, &room_id).await?;
        if room.room_type != RoomType::Group {
            return Err(AppError::validation(
                "anggota ruang langsung tidak dapat diubah",
            ));
        }
        if target_id != auth.user_id && !room.is_owner(&auth.user_id) {
            return Err(AppError::forbidden(
                "hanya pembuat grup yang dapat mengeluarkan anggota",
            ));
        }
        let before = room.mem.len();
        room.mem.retain(|m| m.id != target_id);
        if room.mem.len() == before {
            return Err(AppError::not_found("anggota tidak ditemukan"));
        }
        if room.mem.is_empty() {
            self.repo.delete_room(&auth.org_id, &room.id).await?;
            self.repo.purge_room_data(&auth.org_id, &room.id).await?;
            self.delete_room_from_search(&auth.org_id, &room.id).await;
            return Ok(());
        }
        if room.by == target_id {
            room.by = room.mem[0].id.clone();
        }
        room.upd = self.clock.next();
        self.repo.update_room(&room).await?;
        self.reindex_room(&room).await;
        Ok(())
    }

    pub async fn list_messages(
        &self,
        auth: &AuthUser,
        room_id: &str,
        before: Option<DateTime<Utc>>,
        limit: Option<usize>,
    ) -> Result<MessagePage, AppError> {
        let room = self.room_for_member(auth, room_id).await?;
        let limit = self.resolve_limit(limit, self.policy.page_max);
        let mut rows = self
            .repo
            .list_messages(&auth.org_id, &room.id, before, limit + 1)
            .await?;
        let has_more = rows.len() > limit;
        if has_more {
            rows.truncate(limit);
        }
        let next_before = if has_more {
            rows.last().map(|m| m.at)
        } else {
            None
        };
        rows.reverse();
        Ok(MessagePage {
            items: rows,
            next_before,
        })
    }

    pub async fn send_message(
        &self,
        auth: &AuthUser,
        room_id: &str,
        text: &str,
        attachments: Vec<AttachmentInput>,
    ) -> Result<Message, AppError> {
        let mut room = self.room_for_member(auth, room_id).await?;
        let text = text.trim();
        if text.chars().count() > self.policy.max_text_len {
            return Err(AppError::validation(format!(
                "pesan maksimal {} karakter",
                self.policy.max_text_len
            )));
        }
        if attachments.len() > self.policy.max_attachments {
            return Err(AppError::validation(format!(
                "lampiran maksimal {} berkas",
                self.policy.max_attachments
            )));
        }
        let mut att = Vec::with_capacity(attachments.len());
        for input in attachments {
            att.push(self.resolve_attachment(input).await?);
        }
        if text.is_empty() && att.is_empty() {
            return Err(AppError::bad_request("pesan tidak boleh kosong"));
        }
        let now = self.clock.next();
        let message = Message {
            id: Uuid::new_v4().to_string(),
            org: auth.org_id.clone(),
            room: room.id.clone(),
            by: auth.user_id.clone(),
            name: auth.name.clone(),
            role: auth.role.clone(),
            pic: auth.photo_url.clone(),
            text: text.to_string(),
            att,
            at: now,
            del: None,
        };
        self.repo.insert_message(&message).await?;

        // Keep the member snapshot and room preview fresh.
        if let Some(member) = room.mem.iter_mut().find(|m| m.id == auth.user_id) {
            member.name = auth.name.clone();
            member.role = auth.role.clone();
            member.pic = auth.photo_url.clone();
        }
        room.last = Some(message.to_last());
        room.upd = now;
        self.repo.update_room(&room).await?;
        self.index_message(&message, &room).await;
        Ok(message)
    }

    /// Upload a chat attachment to the asset service over gRPC and return the
    /// asset metadata that can then be referenced by `code` in a message.
    pub async fn upload_attachment(
        &self,
        auth: &AuthUser,
        room_id: &str,
        filename: &str,
        content_type: &str,
        bytes: Vec<u8>,
    ) -> Result<Attachment, AppError> {
        let _room = self.room_for_member(auth, room_id).await?;
        if bytes.is_empty() {
            return Err(AppError::validation("file lampiran kosong"));
        }
        if bytes.len() as i64 > self.policy.max_attachment_bytes {
            return Err(AppError::payload_too_large(format!(
                "ukuran lampiran maksimal {} byte",
                self.policy.max_attachment_bytes
            )));
        }
        let filename = {
            let cleaned = clean_name(filename, 200);
            if cleaned.is_empty() {
                "lampiran".to_string()
            } else {
                cleaned
            }
        };
        let content_type = {
            let normalized = content_type
                .split(';')
                .next()
                .unwrap_or("")
                .trim()
                .to_lowercase();
            if normalized.is_empty() {
                "application/octet-stream".to_string()
            } else {
                normalized
            }
        };
        let info = self
            .asset
            .upload(&filename, &content_type, bytes, false)
            .await
            .map_err(map_asset_error)?;
        self.attachment_from_asset(info)
    }

    pub async fn delete_message(&self, auth: &AuthUser, message_id: &str) -> Result<(), AppError> {
        let message_id = validate_uuid(message_id, "message_id")?;
        let msg = self
            .repo
            .find_message(&auth.org_id, &message_id)
            .await?
            .filter(|m| m.del.is_none())
            .ok_or_else(|| AppError::not_found("pesan tidak ditemukan"))?;
        let room = self
            .repo
            .find_room(&auth.org_id, &msg.room)
            .await?
            .ok_or_else(|| AppError::not_found("ruang tidak ditemukan"))?;
        let can_moderate = room.room_type == RoomType::Group && room.is_owner(&auth.user_id);
        if msg.by != auth.user_id && !can_moderate {
            return Err(AppError::forbidden("anda tidak dapat menghapus pesan ini"));
        }
        let now = self.clock.next();
        self.repo
            .soft_delete_message(&auth.org_id, &msg.id, now)
            .await?;
        if let Err(err) = self.search.delete_doc(&msg.id).await {
            tracing::warn!(error = %err, message_id = %msg.id, "failed to remove message from search index");
        }
        if room.last.as_ref().map(|l| l.id.as_str()) == Some(msg.id.as_str()) {
            let mut room = room;
            room.last = self
                .repo
                .latest_message(&auth.org_id, &room.id)
                .await?
                .map(|m| m.to_last());
            room.upd = now;
            self.repo.update_room(&room).await?;
        }
        Ok(())
    }

    pub async fn mark_read(&self, auth: &AuthUser, room_id: &str) -> Result<(), AppError> {
        let room = self.room_for_member(auth, room_id).await?;
        let now = self.clock.next();
        let state = ReadState {
            id: ReadState::key(&room.id, &auth.user_id),
            org: auth.org_id.clone(),
            room: room.id,
            by: auth.user_id.clone(),
            at: now,
        };
        self.repo.mark_read(&state).await?;
        Ok(())
    }

    /// Global search over rooms and messages, always scoped to the caller's
    /// organization and room membership. Results are verified against the
    /// repository so stale or cross-tenant index entries are never returned.
    pub async fn search(
        &self,
        auth: &AuthUser,
        query: &str,
        limit: Option<usize>,
    ) -> Result<Vec<SearchHit>, AppError> {
        let query = query.trim();
        if query.is_empty() {
            return Err(AppError::validation("kata pencarian wajib diisi"));
        }
        if query.chars().count() < 2 {
            return Ok(Vec::new());
        }
        if query.chars().count() > 120 {
            return Err(AppError::validation("kata pencarian maksimal 120 karakter"));
        }
        let cap = self.search_max.max(1);
        let limit = limit.unwrap_or(self.search_default).clamp(1, cap);
        let hits = self
            .search
            .search(&auth.org_id, &auth.user_id, query, limit)
            .await
            .map_err(map_search_error)?;
        let mut room_ids: Vec<String> = Vec::new();
        let mut message_ids: Vec<String> = Vec::new();
        let mut seen_rooms: HashSet<String> = HashSet::new();
        let mut seen_messages: HashSet<String> = HashSet::new();
        for hit in &hits {
            if hit.kind != "room" && hit.kind != "message" {
                continue;
            }
            if seen_rooms.insert(hit.room.clone()) {
                room_ids.push(hit.room.clone());
            }
            if hit.kind == "message" && seen_messages.insert(hit.id.clone()) {
                message_ids.push(hit.id.clone());
            }
        }
        let rooms = self.repo.find_rooms(&auth.org_id, &room_ids).await?;
        let messages = self.repo.find_messages(&auth.org_id, &message_ids).await?;

        let mut out = Vec::with_capacity(hits.len());
        for mut hit in hits {
            let Some(room) = rooms.get(&hit.room) else {
                continue;
            };
            if !room.has_member(&auth.user_id) {
                continue;
            }
            if hit.kind == "room" {
                hit.title = if room.room_type == RoomType::Group {
                    room.name.clone()
                } else {
                    room.other_member(&auth.user_id)
                        .map(|m| m.name.clone())
                        .filter(|n| !n.trim().is_empty())
                        .unwrap_or_else(|| "Chat".to_string())
                };
                hit.body = room_preview(room);
            } else if hit.kind == "message" {
                let Some(message) = messages.get(&hit.id) else {
                    continue;
                };
                if message.del.is_some() || message.room != hit.room {
                    continue;
                }
                hit.title = message.name.clone();
                hit.body = message.preview_text();
                hit.sender_id = Some(message.by.clone());
                hit.sender_name = Some(message.name.clone());
                hit.at = message.at;
            } else {
                continue;
            }
            out.push(hit);
            if out.len() >= limit {
                break;
            }
        }
        Ok(out)
    }

    async fn index_room(&self, room: &Room) {
        if let Err(err) = self.search.upsert_docs(&[room_search_doc(room)]).await {
            tracing::warn!(error = %err, room_id = %room.id, "failed to index room for search");
        }
    }

    async fn index_message(&self, message: &Message, room: &Room) {
        if let Err(err) = self
            .search
            .upsert_docs(&[message_search_doc(message, room)])
            .await
        {
            tracing::warn!(error = %err, message_id = %message.id, "failed to index message for search");
        }
    }

    async fn reindex_room(&self, room: &Room) {
        let mut docs = vec![room_search_doc(room)];
        match self.repo.all_messages(&room.org, &room.id).await {
            Ok(messages) => {
                for message in &messages {
                    docs.push(message_search_doc(message, room));
                }
            }
            Err(err) => {
                tracing::warn!(error = %err, room_id = %room.id, "failed to load room messages for reindex");
            }
        }
        if let Err(err) = self.search.upsert_docs(&docs).await {
            tracing::warn!(error = %err, room_id = %room.id, "failed to reindex room for search");
        }
    }

    async fn delete_room_from_search(&self, org: &str, room_id: &str) {
        if let Err(err) = self.search.delete_room(org, room_id).await {
            tracing::warn!(error = %err, room_id = %room_id, "failed to remove room from search index");
        }
    }

    fn append_members(
        &self,
        mem: &mut Vec<Member>,
        members: &[MemberInput],
        now: DateTime<Utc>,
    ) -> Result<(), AppError> {
        let mut existing: HashSet<String> = mem.iter().map(|m| m.id.clone()).collect();
        for input in members {
            let id = validate_uuid(&input.id, "member_ids")?;
            if !existing.insert(id.clone()) {
                continue;
            }
            let display = input
                .name
                .as_deref()
                .map(|n| clean_name(n, self.policy.max_name_len))
                .filter(|n| !n.is_empty())
                .unwrap_or_else(|| "Pengguna".to_string());
            mem.push(Member {
                id,
                name: display,
                role: "user".to_string(),
                pic: None,
                at: now,
            });
        }
        Ok(())
    }

    async fn room_for_member(&self, auth: &AuthUser, room_id: &str) -> Result<Room, AppError> {
        let room_id = validate_uuid(room_id, "room_id")?;
        let room = self
            .repo
            .find_room(&auth.org_id, &room_id)
            .await?
            .ok_or_else(|| AppError::not_found("ruang tidak ditemukan"))?;
        if !room.has_member(&auth.user_id) {
            return Err(AppError::forbidden("anda bukan anggota ruang ini"));
        }
        Ok(room)
    }

    async fn room_view(&self, room: Room, user_id: &str) -> Result<RoomView, AppError> {
        let last_read = self.repo.last_read(&room.org, &room.id, user_id).await?;
        let unread = self
            .repo
            .count_unread(&room.org, &room.id, user_id, last_read)
            .await?;
        Ok(RoomView { room, unread })
    }

    async fn ensure_room_quota(&self, org: &str, user_id: &str) -> Result<(), AppError> {
        let rooms = self
            .repo
            .list_rooms(org, user_id, self.policy.max_rooms)
            .await?;
        if rooms.len() >= self.policy.max_rooms {
            return Err(AppError::conflict(format!(
                "batas ruang per pengguna adalah {}",
                self.policy.max_rooms
            )));
        }
        Ok(())
    }

    fn resolve_limit(&self, raw: Option<usize>, max: usize) -> usize {
        let cap = max.min(self.policy.page_max).max(1);
        raw.unwrap_or(self.policy.page_default).clamp(1, cap.max(1))
    }

    async fn resolve_attachment(&self, input: AttachmentInput) -> Result<Attachment, AppError> {
        if let Some(code) = input
            .code
            .as_deref()
            .map(str::trim)
            .filter(|c| !c.is_empty())
        {
            let info = self.asset.get(code).await.map_err(map_asset_error)?;
            return self.attachment_from_asset(info);
        }
        self.validate_url_attachment(input)
    }

    fn attachment_from_asset(&self, info: AssetInfo) -> Result<Attachment, AppError> {
        if info.code.trim().is_empty() {
            return Err(AppError::Internal("asset code is empty".into()));
        }
        if info.size_bytes > self.policy.max_attachment_bytes {
            return Err(AppError::payload_too_large(format!(
                "ukuran lampiran maksimal {} byte",
                self.policy.max_attachment_bytes
            )));
        }
        let name = {
            let cleaned = clean_name(&info.filename, 180);
            if cleaned.is_empty() {
                "lampiran".to_string()
            } else {
                cleaned
            }
        };
        let mime = {
            let raw = info.content_type.trim().to_lowercase();
            if raw.is_empty() {
                "application/octet-stream".to_string()
            } else {
                raw.chars().take(120).collect::<String>()
            }
        };
        Ok(Attachment {
            id: Uuid::new_v4().to_string(),
            code: Some(info.code),
            url: info.content_url,
            name,
            mime,
            size: info.size_bytes.max(0),
        })
    }

    fn validate_url_attachment(&self, input: AttachmentInput) -> Result<Attachment, AppError> {
        let url = input.url.trim();
        if url.is_empty() || url.chars().count() > 2048 {
            return Err(AppError::validation("url lampiran tidak valid"));
        }
        if url.chars().any(|c| c.is_control() || c.is_whitespace()) {
            return Err(AppError::validation("url lampiran tidak valid"));
        }
        if !(url.starts_with("http://") || url.starts_with("https://") || url.starts_with('/')) {
            return Err(AppError::validation(
                "url lampiran harus berupa URL http(s) atau path absolut",
            ));
        }
        let name = clean_name(
            if input.name.trim().is_empty() {
                "lampiran"
            } else {
                input.name.trim()
            },
            180,
        );
        let mime = {
            let raw = if input.mime.trim().is_empty() {
                "application/octet-stream"
            } else {
                input.mime.trim()
            };
            let lower = raw.to_lowercase();
            lower.chars().take(120).collect::<String>()
        };
        let size = input.size.clamp(0, self.policy.max_attachment_bytes);
        Ok(Attachment {
            id: Uuid::new_v4().to_string(),
            code: None,
            url: url.to_string(),
            name,
            mime,
            size,
        })
    }
}

fn map_search_error(err: SearchError) -> AppError {
    tracing::warn!(error = %err, "search backend request failed");
    AppError::unavailable("layanan pencarian tidak tersedia")
}

fn room_search_doc(room: &Room) -> SearchDoc {
    let member_names = room
        .mem
        .iter()
        .map(|m| m.name.clone())
        .filter(|n| !n.trim().is_empty())
        .collect::<Vec<_>>()
        .join(" ");
    let title = if room.room_type == RoomType::Group {
        room.name.clone()
    } else {
        member_names.clone()
    };
    SearchDoc {
        id: room.id.clone(),
        org: room.org.clone(),
        kind: "room".to_string(),
        room: room.id.clone(),
        title,
        body: member_names,
        members: room.mem.iter().map(|m| m.id.clone()).collect(),
        sender_id: None,
        sender_name: None,
        at: room.at,
    }
}

fn message_search_doc(message: &Message, room: &Room) -> SearchDoc {
    SearchDoc {
        id: message.id.clone(),
        org: message.org.clone(),
        kind: "message".to_string(),
        room: message.room.clone(),
        title: message.name.clone(),
        body: message.preview_text(),
        members: room.mem.iter().map(|m| m.id.clone()).collect(),
        sender_id: Some(message.by.clone()),
        sender_name: Some(message.name.clone()),
        at: message.at,
    }
}

fn room_preview(room: &Room) -> String {
    if room.room_type == RoomType::Group {
        return room.name.clone();
    }
    room.mem
        .iter()
        .map(|m| m.name.clone())
        .filter(|n| !n.trim().is_empty())
        .collect::<Vec<_>>()
        .join(", ")
}

fn map_asset_error(err: AssetError) -> AppError {
    match err {
        AssetError::NotFound(_) => AppError::validation("lampiran tidak ditemukan"),
        AssetError::InvalidArgument(_) => AppError::validation("lampiran tidak valid"),
        AssetError::PayloadTooLarge(_) => {
            AppError::payload_too_large("ukuran lampiran melebihi batas")
        }
        AssetError::Unavailable(_) => AppError::unavailable("layanan aset tidak tersedia"),
        AssetError::Internal(detail) => AppError::Internal(detail),
    }
}

fn member_from_auth(auth: &AuthUser, at: DateTime<Utc>) -> Member {
    Member {
        id: auth.user_id.clone(),
        name: auth.name.clone(),
        role: auth.role.clone(),
        pic: auth.photo_url.clone(),
        at,
    }
}

fn validate_uuid(raw: &str, field: &str) -> Result<String, AppError> {
    let trimmed = raw.trim();
    let parsed = Uuid::parse_str(trimmed)
        .map_err(|_| AppError::validation(format!("{field} tidak valid")))?;
    Ok(parsed.to_string())
}

fn clean_name(raw: &str, max_chars: usize) -> String {
    let cleaned: String = raw
        .trim()
        .chars()
        .filter(|c| !c.is_control())
        .take(max_chars)
        .collect();
    cleaned
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::Config;
    use crate::features::chat::infrastructure::memory_repository::MemoryChatRepository;
    use crate::integration::asset::{MemoryAssetGateway, UnavailableAssetGateway};
    use chrono::TimeZone;

    fn user(id: &str, name: &str, org: &str) -> AuthUser {
        AuthUser {
            user_id: id.to_string(),
            org_id: org.to_string(),
            name: name.to_string(),
            role: "teacher".to_string(),
            photo_url: None,
        }
    }

    fn harness() -> (ChatService, Arc<MemoryChatRepository>) {
        let cfg = Config::default();
        let repo = Arc::new(MemoryChatRepository::new());
        let search = Arc::new(crate::features::search::MemorySearchGateway::new());
        let clock = Clock::fixed(Utc.with_ymd_and_hms(2027, 1, 1, 8, 0, 0).unwrap());
        let service = ChatService::new(
            repo.clone(),
            Arc::new(MemoryAssetGateway::new("http://asset.test")),
            search,
            &cfg.chat,
            &cfg.search,
        )
        .with_clock(clock);
        (service, repo)
    }

    fn ids() -> (String, String, String, String) {
        (
            "11111111-1111-4111-8111-111111111111".into(),
            "22222222-2222-4222-8222-222222222222".into(),
            "33333333-3333-4333-8333-333333333333".into(),
            "44444444-4444-4444-8444-444444444444".into(),
        )
    }

    #[tokio::test]
    async fn direct_room_is_idempotent_and_scoped_to_org() {
        let (svc, _) = harness();
        let (alice, bob, carol, _) = ids();
        let a = user(&alice, "Alice", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa");
        let b = user(&bob, "Bob", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa");
        let c = user(&carol, "Carol", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb");

        let (room1, created) = svc.create_direct_room(&a, &bob, Some("Bob")).await.unwrap();
        assert!(created);
        assert_eq!(room1.room.room_type, RoomType::Direct);
        assert_eq!(room1.room.mem.len(), 2);
        let (room2, created2) = svc.create_direct_room(&b, &alice, None).await.unwrap();
        assert!(!created2);
        assert_eq!(room1.room.id, room2.room.id);

        let (room3, created3) = svc.create_direct_room(&c, &bob, None).await.unwrap();
        assert!(created3);
        assert_ne!(room3.room.id, room1.room.id);

        let err = svc.create_direct_room(&a, &alice, None).await.unwrap_err();
        assert_eq!(err.code(), "VALIDATION_FAILED");
        assert_eq!(err.status(), rocket::http::Status::BadRequest);

        let err = svc
            .create_direct_room(&a, "not-a-uuid", None)
            .await
            .unwrap_err();
        assert_eq!(err.code(), "VALIDATION_FAILED");
    }

    #[tokio::test]
    async fn group_validation_membership_and_owner_transfer() {
        let (svc, _) = harness();
        let (alice, bob, carol, dave) = ids();
        let org = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa".to_string();
        let a = user(&alice, "Alice", &org);
        let b = user(&bob, "Bob", &org);

        assert!(svc.create_group_room(&a, "  ", &[]).await.is_err());
        assert!(svc.create_group_room(&a, "Kelas", &[]).await.is_err());
        assert!(svc
            .create_group_room(
                &a,
                "Kelas",
                &[MemberInput {
                    id: alice.clone(),
                    name: None
                }]
            )
            .await
            .is_err());

        let room = svc
            .create_group_room(
                &a,
                "  Kelas X  ",
                &[
                    MemberInput {
                        id: bob.clone(),
                        name: Some("  Bob  ".into()),
                    },
                    MemberInput {
                        id: bob.clone(),
                        name: None,
                    },
                ],
            )
            .await
            .unwrap();
        assert_eq!(room.room.name, "Kelas X");
        assert_eq!(room.room.mem.len(), 2);
        assert_eq!(room.room.room_type, RoomType::Group);

        // Non-owner cannot add/remove.
        let err = svc
            .add_members(
                &b,
                &room.room.id,
                &[MemberInput {
                    id: carol.clone(),
                    name: None,
                }],
            )
            .await
            .unwrap_err();
        assert_eq!(err.code(), "FORBIDDEN");

        let updated = svc
            .add_members(
                &a,
                &room.room.id,
                &[MemberInput {
                    id: carol.clone(),
                    name: Some("Carol".into()),
                }],
            )
            .await
            .unwrap();
        assert_eq!(updated.room.mem.len(), 3);

        // Direct rooms reject membership changes.
        let (direct, _) = svc.create_direct_room(&a, &bob, None).await.unwrap();
        assert!(svc
            .add_members(
                &a,
                &direct.room.id,
                &[MemberInput {
                    id: carol.clone(),
                    name: None
                }]
            )
            .await
            .is_err());
        assert!(svc.remove_member(&a, &direct.room.id, &bob).await.is_err());

        // Owner leaves -> ownership transfers to the next member.
        svc.remove_member(&a, &room.room.id, &alice).await.unwrap();
        let stored = svc.get_room(&b, &room.room.id).await.unwrap();
        assert_eq!(stored.room.by, bob);
        assert!(!stored.room.has_member(&alice));

        // Removing missing member is not found; owner can remove others.
        let err = svc
            .remove_member(&b, &room.room.id, &dave)
            .await
            .unwrap_err();
        assert_eq!(err.code(), "NOT_FOUND");
        svc.remove_member(&b, &room.room.id, &carol).await.unwrap();

        // Last member leaving deletes the room and its data.
        svc.remove_member(&b, &room.room.id, &bob).await.unwrap();
        let err = svc.get_room(&b, &room.room.id).await.unwrap_err();
        assert_eq!(err.code(), "NOT_FOUND");
    }

    #[tokio::test]
    async fn send_message_validates_and_updates_room_preview_and_snapshot() {
        let (svc, repo) = harness();
        let (alice, bob, _, _) = ids();
        let org = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa".to_string();
        let mut a = user(&alice, "Alice", &org);
        let b = user(&bob, "Bob", &org);

        let (room, _) = svc.create_direct_room(&a, &bob, Some("Bob")).await.unwrap();
        let room_id = room.room.id.clone();

        let empty_err = svc
            .send_message(&a, &room_id, "   ", vec![])
            .await
            .unwrap_err();
        assert_eq!(empty_err.code(), "BAD_REQUEST");

        let long = "x".repeat(svc.policy().max_text_len + 1);
        assert_eq!(
            svc.send_message(&a, &room_id, &long, vec![])
                .await
                .unwrap_err()
                .code(),
            "VALIDATION_FAILED"
        );

        let bad_att = AttachmentInput {
            code: None,
            url: "javascript:alert(1)".into(),
            name: "x".into(),
            mime: "text/html".into(),
            size: 10,
        };
        assert_eq!(
            svc.send_message(&a, &room_id, "hi", vec![bad_att])
                .await
                .unwrap_err()
                .code(),
            "VALIDATION_FAILED"
        );

        let att = AttachmentInput {
            code: None,
            url: " https://cdn.test/uploads/chat/file.pdf ".into(),
            name: "  modul.pdf ".into(),
            mime: " APPLICATION/PDF ".into(),
            size: 9_999_999_999,
        };
        let msg = svc
            .send_message(&a, &room_id, "  halo  ", vec![att])
            .await
            .unwrap();
        assert_eq!(msg.text, "halo");
        assert_eq!(msg.name, "Alice");
        assert_eq!(msg.att.len(), 1);
        assert_eq!(msg.att[0].url, "https://cdn.test/uploads/chat/file.pdf");
        assert_eq!(msg.att[0].name, "modul.pdf");
        assert_eq!(msg.att[0].mime, "application/pdf");
        assert_eq!(msg.att[0].size, svc.policy().max_attachment_bytes);

        // Sender snapshot refresh when profile changes.
        a.name = "Alice Baru".into();
        let msg2 = svc
            .send_message(&a, &room_id, "kedua", vec![])
            .await
            .unwrap();
        let view = svc.get_room(&b, &room_id).await.unwrap();
        assert_eq!(view.room.last.as_ref().unwrap().text, "kedua");
        assert_eq!(view.room.member(&alice).unwrap().name, "Alice Baru");
        assert_eq!(view.unread, 2);
        assert_eq!(repo.message_count(), 2);

        let page1 = svc
            .list_messages(&b, &room_id, None, Some(1))
            .await
            .unwrap();
        assert_eq!(page1.items.len(), 1);
        assert_eq!(page1.items[0].id, msg2.id);
        assert!(page1.next_before.is_some());

        let page2 = svc
            .list_messages(&b, &room_id, page1.next_before, Some(1))
            .await
            .unwrap();
        assert_eq!(page2.items.len(), 1);
        assert_eq!(page2.items[0].id, msg.id);
        assert!(page2.next_before.is_none());
    }

    #[tokio::test]
    async fn attachment_count_limit_and_member_access() {
        let (svc, _) = harness();
        let (alice, bob, carol, _) = ids();
        let org = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa".to_string();
        let a = user(&alice, "Alice", &org);
        let c = user(&carol, "Carol", &org);
        let (room, _) = svc.create_direct_room(&a, &bob, Some("Bob")).await.unwrap();
        let room_id = room.room.id;

        // Non-member cannot read/send/mark.
        assert_eq!(
            svc.get_room(&c, &room_id).await.unwrap_err().code(),
            "FORBIDDEN"
        );
        assert_eq!(
            svc.list_messages(&c, &room_id, None, None)
                .await
                .unwrap_err()
                .code(),
            "FORBIDDEN"
        );
        assert_eq!(
            svc.send_message(&c, &room_id, "hi", vec![])
                .await
                .unwrap_err()
                .code(),
            "FORBIDDEN"
        );

        let too_many = (0..=svc.policy().max_attachments)
            .map(|i| AttachmentInput {
                code: None,
                url: format!("/uploads/chat/{i}.png"),
                name: "a.png".into(),
                mime: "image/png".into(),
                size: 1,
            })
            .collect::<Vec<_>>();
        assert_eq!(
            svc.send_message(&a, &room_id, "", too_many)
                .await
                .unwrap_err()
                .code(),
            "VALIDATION_FAILED"
        );

        // Relative URL and attachment-only message are accepted.
        let ok = svc
            .send_message(
                &a,
                &room_id,
                "",
                vec![AttachmentInput {
                    code: None,
                    url: "/uploads/chat/a.png".into(),
                    name: "".into(),
                    mime: "".into(),
                    size: -5,
                }],
            )
            .await
            .unwrap();
        assert_eq!(ok.att[0].name, "lampiran");
        assert_eq!(ok.att[0].mime, "application/octet-stream");
        assert_eq!(ok.att[0].size, 0);
    }

    #[tokio::test]
    async fn read_markers_delete_and_preview_recompute() {
        let (svc, _) = harness();
        let (alice, bob, _, _) = ids();
        let org = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa".to_string();
        let a = user(&alice, "Alice", &org);
        let b = user(&bob, "Bob", &org);
        let (room, _) = svc.create_direct_room(&a, &bob, Some("Bob")).await.unwrap();
        let room_id = room.room.id;

        let m1 = svc
            .send_message(&a, &room_id, "satu", vec![])
            .await
            .unwrap();
        let m2 = svc.send_message(&b, &room_id, "dua", vec![]).await.unwrap();
        let view = svc.get_room(&a, &room_id).await.unwrap();
        assert_eq!(view.unread, 1);

        svc.mark_read(&a, &room_id).await.unwrap();
        assert_eq!(svc.get_room(&a, &room_id).await.unwrap().unread, 0);
        assert_eq!(svc.get_room(&b, &room_id).await.unwrap().unread, 1);

        // Bob's message is owned by Bob: Alice cannot delete it.
        assert_eq!(
            svc.delete_message(&a, &m2.id).await.unwrap_err().code(),
            "FORBIDDEN"
        );
        // Bob deletes his latest message -> room preview falls back to m1.
        svc.delete_message(&b, &m2.id).await.unwrap();
        let view = svc.get_room(&a, &room_id).await.unwrap();
        assert_eq!(view.room.last.as_ref().unwrap().id, m1.id);
        // Already-deleted is not found.
        assert_eq!(
            svc.delete_message(&b, &m2.id).await.unwrap_err().code(),
            "NOT_FOUND"
        );
        // Alice created the direct room so she is owner and may moderate.
        svc.delete_message(&a, &m1.id).await.unwrap();
        assert!(svc
            .get_room(&a, &room_id)
            .await
            .unwrap()
            .room
            .last
            .is_none());
        assert_eq!(
            svc.delete_message(&a, "not-uuid").await.unwrap_err().code(),
            "VALIDATION_FAILED"
        );
    }

    #[tokio::test]
    async fn room_quota_and_list_limit_are_policy_driven() {
        let cfg = Config::default();
        let mut chat = cfg.chat.clone();
        chat.max_rooms = 1;
        chat.page_max = 5;
        let repo = Arc::new(MemoryChatRepository::new());
        let search = Arc::new(crate::features::search::MemorySearchGateway::new());
        let svc = ChatService::new(
            repo,
            Arc::new(MemoryAssetGateway::new("http://asset.test")),
            search,
            &chat,
            &cfg.search,
        );
        let (alice, bob, carol, _) = ids();
        let org = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa".to_string();
        let a = user(&alice, "Alice", &org);

        svc.create_direct_room(&a, &bob, None).await.unwrap();
        let err = svc.create_direct_room(&a, &carol, None).await.unwrap_err();
        assert_eq!(err.code(), "CONFLICT");

        let listed = svc.list_rooms(&a, Some(999)).await.unwrap();
        assert_eq!(listed.len(), 1);
        assert_eq!(svc.resolve_limit(None, 100), 5);
        assert_eq!(svc.resolve_limit(Some(0), 100), 1);
    }

    #[tokio::test]
    async fn asset_upload_returns_code_and_resolves_message_attachments() {
        let cfg = Config::default();
        let repo = Arc::new(MemoryChatRepository::new());
        let asset = Arc::new(MemoryAssetGateway::new("http://asset.test"));
        let clock = Clock::fixed(Utc.with_ymd_and_hms(2027, 1, 1, 8, 0, 0).unwrap());
        let search = Arc::new(crate::features::search::MemorySearchGateway::new());
        let svc =
            ChatService::new(repo, asset.clone(), search, &cfg.chat, &cfg.search).with_clock(clock);
        let (alice, bob, carol, _) = ids();
        let org = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa".to_string();
        let a = user(&alice, "Alice", &org);
        let c = user(&carol, "Carol", &org);
        let (room, _) = svc.create_direct_room(&a, &bob, Some("Bob")).await.unwrap();
        let room_id = room.room.id;

        let pending = svc
            .upload_attachment(
                &a,
                &room_id,
                "../../modul.pdf",
                "Application/PDF; charset=binary",
                b"hello".to_vec(),
            )
            .await
            .unwrap();
        let code = pending.code.clone().expect("asset code");
        assert!(code.starts_with("AST-"));
        assert_eq!(pending.name, "modul.pdf");
        assert_eq!(pending.mime, "application/pdf");
        assert_eq!(pending.size, 5);
        assert_eq!(
            pending.url,
            format!("http://asset.test/api/v1/assets/{code}/content")
        );
        assert_eq!(asset.count(), 1);
        assert_eq!(asset.stored_bytes(&code).unwrap(), b"hello");

        // Non-member cannot upload; empty file and unavailable are rejected.
        assert_eq!(
            svc.upload_attachment(&c, &room_id, "a.txt", "text/plain", b"x".to_vec())
                .await
                .unwrap_err()
                .code(),
            "FORBIDDEN"
        );
        assert_eq!(
            svc.upload_attachment(&a, &room_id, "a.txt", "text/plain", vec![])
                .await
                .unwrap_err()
                .code(),
            "VALIDATION_FAILED"
        );

        // Sending by asset code resolves canonical metadata from the gateway,
        // ignoring spoofed client url/name/mime/size fields.
        let msg = svc
            .send_message(
                &a,
                &room_id,
                "",
                vec![AttachmentInput {
                    code: Some(code.clone()),
                    url: "https://evil.test/x".into(),
                    name: "evil.exe".into(),
                    mime: "application/x-msdownload".into(),
                    size: 999,
                }],
            )
            .await
            .unwrap();
        assert_eq!(msg.att.len(), 1);
        assert_eq!(msg.att[0].code.as_deref(), Some(code.as_str()));
        assert_eq!(msg.att[0].url, pending.url);
        assert_eq!(msg.att[0].name, "modul.pdf");
        assert_eq!(msg.att[0].mime, "application/pdf");
        assert_eq!(msg.att[0].size, 5);

        let err = svc
            .send_message(
                &a,
                &room_id,
                "x",
                vec![AttachmentInput {
                    code: Some("AST-MISSING".into()),
                    url: String::new(),
                    name: String::new(),
                    mime: String::new(),
                    size: 0,
                }],
            )
            .await
            .unwrap_err();
        assert_eq!(err.code(), "VALIDATION_FAILED");
    }

    #[tokio::test]
    async fn asset_unavailable_and_size_limit_errors() {
        let cfg = Config::default();
        let repo = Arc::new(MemoryChatRepository::new());
        let svc = ChatService::new(
            repo.clone(),
            Arc::new(UnavailableAssetGateway::new("asset down")),
            Arc::new(crate::features::search::MemorySearchGateway::new()),
            &cfg.chat,
            &cfg.search,
        );
        let (alice, bob, _, _) = ids();
        let org = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa".to_string();
        let a = user(&alice, "Alice", &org);
        let _ = &bob;
        let (room, _) = svc.create_direct_room(&a, &bob, None).await.unwrap();
        let err = svc
            .upload_attachment(&a, &room.room.id, "a.txt", "text/plain", b"x".to_vec())
            .await
            .unwrap_err();
        assert_eq!(err.code(), "SERVICE_UNAVAILABLE");
        assert_eq!(err.status(), rocket::http::Status::ServiceUnavailable);

        let mut chat = cfg.chat.clone();
        chat.max_attachment_bytes = 4;
        let svc2 = ChatService::new(
            repo,
            Arc::new(MemoryAssetGateway::new("http://asset.test")),
            Arc::new(crate::features::search::MemorySearchGateway::new()),
            &chat,
            &cfg.search,
        );
        let err = svc2
            .upload_attachment(
                &a,
                &room.room.id,
                "big.txt",
                "text/plain",
                b"12345".to_vec(),
            )
            .await
            .unwrap_err();
        assert_eq!(err.code(), "PAYLOAD_TOO_LARGE");
        assert_eq!(err.status(), rocket::http::Status::PayloadTooLarge);
    }
}
