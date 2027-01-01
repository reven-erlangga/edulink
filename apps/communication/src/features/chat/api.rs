//! HTTP API for the chat feature: Rocket routes, request DTOs, and response
//! shaping. Application errors are rendered as stable JSON error bodies.

use std::sync::Arc;

use chrono::{DateTime, Utc};
use rocket::form::{Form, FromForm};
use rocket::fs::TempFile;
use rocket::http::Status;
use rocket::serde::json::Json;
use rocket::tokio::io::AsyncReadExt;
use rocket::{delete, get, post, State};
use serde::{Deserialize, Serialize};

use crate::auth::ChatAuth;
use crate::error::AppError;
use crate::features::chat::application::service::{
    AttachmentInput, ChatService, MemberInput, MessagePage, RoomView,
};
use crate::features::chat::domain::entity::{LastMessage, Member, Message, Room, RoomType};
use crate::features::search::SearchHit;

#[derive(Clone)]
pub struct AppState {
    pub service: Arc<ChatService>,
}

#[derive(Debug, Serialize)]
pub struct HealthResponse {
    pub status: &'static str,
}

#[get("/healthz")]
pub async fn health(state: &State<AppState>) -> Result<Json<HealthResponse>, AppError> {
    state.service.health().await?;
    Ok(Json(HealthResponse { status: "ok" }))
}

#[derive(Debug, Serialize)]
pub struct MeResponse {
    pub user_id: String,
    pub org_id: String,
    pub name: String,
    pub role: String,
    pub photo_url: Option<String>,
}

#[get("/api/v1/me")]
pub async fn me(auth: ChatAuth) -> Result<Json<MeResponse>, AppError> {
    let user = auth.user()?;
    Ok(Json(MeResponse {
        user_id: user.user_id,
        org_id: user.org_id,
        name: user.name,
        role: user.role,
        photo_url: user.photo_url,
    }))
}

#[derive(Debug, Deserialize)]
pub struct DirectRoomRequest {
    pub user_id: String,
    #[serde(default)]
    pub name: Option<String>,
}

#[derive(Debug, Deserialize)]
pub struct MemberRequest {
    pub user_id: String,
    #[serde(default)]
    pub name: Option<String>,
}

#[derive(Debug, Default, Deserialize)]
pub struct MembersRequest {
    #[serde(default)]
    pub member_ids: Vec<String>,
    #[serde(default)]
    pub members: Vec<MemberRequest>,
}

impl MembersRequest {
    fn into_inputs(self) -> Vec<MemberInput> {
        let mut out = self
            .member_ids
            .into_iter()
            .map(|id| MemberInput { id, name: None })
            .collect::<Vec<_>>();
        out.extend(self.members.into_iter().map(|m| MemberInput {
            id: m.user_id,
            name: m.name,
        }));
        out
    }
}

#[derive(Debug, Deserialize)]
pub struct GroupRoomRequest {
    pub name: String,
    #[serde(default)]
    pub member_ids: Vec<String>,
    #[serde(default)]
    pub members: Vec<MemberRequest>,
}

#[derive(Debug, Deserialize)]
pub struct AttachmentRequest {
    #[serde(default, alias = "asset_code")]
    pub code: Option<String>,
    #[serde(default)]
    pub url: String,
    #[serde(default)]
    pub name: String,
    #[serde(default)]
    pub mime: String,
    #[serde(default)]
    pub size: i64,
}

#[derive(Debug, Deserialize)]
pub struct SendMessageRequest {
    #[serde(default, alias = "body")]
    pub text: String,
    #[serde(default, alias = "att")]
    pub attachments: Vec<AttachmentRequest>,
}

#[derive(Debug, Serialize)]
pub struct MemberResponse {
    pub user_id: String,
    pub name: String,
    pub role: String,
    pub photo_url: Option<String>,
    pub joined_at: DateTime<Utc>,
}

#[derive(Debug, Serialize)]
pub struct LastMessageResponse {
    pub id: String,
    pub sender_user_id: String,
    pub sender_name: String,
    pub body: String,
    pub created_at: DateTime<Utc>,
}

#[derive(Debug, Serialize)]
pub struct RoomResponse {
    pub id: String,
    #[serde(rename = "type")]
    pub room_type: &'static str,
    pub name: String,
    pub title: String,
    pub members: Vec<MemberResponse>,
    pub created_by: String,
    pub created_at: DateTime<Utc>,
    pub updated_at: DateTime<Utc>,
    pub last_message: Option<LastMessageResponse>,
    pub unread_count: i64,
}

#[derive(Debug, Serialize)]
pub struct RoomListResponse {
    pub items: Vec<RoomResponse>,
}

#[derive(Debug, Serialize)]
pub struct AttachmentResponse {
    pub id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub code: Option<String>,
    pub url: String,
    pub name: String,
    pub mime: String,
    pub size: i64,
}

#[derive(Debug, Serialize)]
pub struct MessageResponse {
    pub id: String,
    pub room_id: String,
    pub sender_user_id: String,
    pub sender_name: String,
    pub sender_role: String,
    pub sender_photo_url: Option<String>,
    pub body: String,
    pub created_at: DateTime<Utc>,
    pub mine: bool,
    pub attachments: Vec<AttachmentResponse>,
    pub deleted: bool,
}

#[derive(Debug, Serialize)]
pub struct MessageListResponse {
    pub items: Vec<MessageResponse>,
    pub next_before: Option<DateTime<Utc>>,
}

#[derive(Debug, Serialize)]
pub struct OkResponse {
    pub ok: bool,
}

#[derive(Debug, Serialize)]
pub struct SearchHitResponse {
    pub id: String,
    pub kind: String,
    pub room_id: String,
    pub title: String,
    pub body: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sender_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sender_name: Option<String>,
    pub created_at: DateTime<Utc>,
}

#[derive(Debug, Serialize)]
pub struct SearchResponse {
    pub items: Vec<SearchHitResponse>,
}

fn to_search_hit(hit: SearchHit) -> SearchHitResponse {
    SearchHitResponse {
        id: hit.id,
        kind: hit.kind,
        room_id: hit.room,
        title: hit.title,
        body: hit.body,
        sender_id: hit.sender_id,
        sender_name: hit.sender_name,
        created_at: hit.at,
    }
}

fn to_member_response(member: &Member) -> MemberResponse {
    MemberResponse {
        user_id: member.id.clone(),
        name: member.name.clone(),
        role: member.role.clone(),
        photo_url: member.pic.clone(),
        joined_at: member.at,
    }
}

fn to_last_response(last: &LastMessage) -> LastMessageResponse {
    LastMessageResponse {
        id: last.id.clone(),
        sender_user_id: last.by.clone(),
        sender_name: last.name.clone(),
        body: last.text.clone(),
        created_at: last.at,
    }
}

fn room_title(room: &Room, user_id: &str) -> String {
    if room.room_type == RoomType::Group {
        return room.name.clone();
    }
    room.other_member(user_id)
        .map(|m| m.name.clone())
        .filter(|n| !n.trim().is_empty())
        .unwrap_or_else(|| "Chat".to_string())
}

fn to_room_response(view: RoomView, user_id: &str) -> RoomResponse {
    let room = view.room;
    RoomResponse {
        id: room.id.clone(),
        room_type: room.room_type.as_str(),
        name: room.name.clone(),
        title: room_title(&room, user_id),
        members: room.mem.iter().map(to_member_response).collect(),
        created_by: room.by,
        created_at: room.at,
        updated_at: room.upd,
        last_message: room.last.as_ref().map(to_last_response),
        unread_count: view.unread,
    }
}

fn to_attachment_response(
    a: crate::features::chat::domain::entity::Attachment,
) -> AttachmentResponse {
    AttachmentResponse {
        id: a.id,
        code: a.code,
        url: a.url,
        name: a.name,
        mime: a.mime,
        size: a.size,
    }
}

fn to_message_response(msg: Message, me: &str) -> MessageResponse {
    MessageResponse {
        id: msg.id,
        room_id: msg.room,
        sender_user_id: msg.by.clone(),
        sender_name: msg.name,
        sender_role: msg.role,
        sender_photo_url: msg.pic,
        body: msg.text,
        created_at: msg.at,
        mine: msg.by == me,
        attachments: msg.att.into_iter().map(to_attachment_response).collect(),
        deleted: msg.del.is_some(),
    }
}

fn parse_limit(raw: Option<String>) -> Result<Option<usize>, AppError> {
    match raw {
        None => Ok(None),
        Some(v) if v.trim().is_empty() => Ok(None),
        Some(v) => v
            .trim()
            .parse::<usize>()
            .map(Some)
            .map_err(|_| AppError::validation("limit harus berupa angka bulat positif")),
    }
}

fn parse_before(raw: Option<String>) -> Result<Option<DateTime<Utc>>, AppError> {
    match raw {
        None => Ok(None),
        Some(v) if v.trim().is_empty() => Ok(None),
        Some(v) => DateTime::parse_from_rfc3339(v.trim())
            .map(|dt| Some(dt.with_timezone(&Utc)))
            .map_err(|_| AppError::validation("format before harus RFC3339")),
    }
}

#[post("/api/v1/rooms/direct", data = "<body>")]
pub async fn create_direct_room(
    auth: ChatAuth,
    state: &State<AppState>,
    body: Json<DirectRoomRequest>,
) -> Result<(Status, Json<RoomResponse>), AppError> {
    let user = auth.user()?;
    let input = body.into_inner();
    let (view, created) = state
        .service
        .create_direct_room(&user, &input.user_id, input.name.as_deref())
        .await?;
    let status = if created { Status::Created } else { Status::Ok };
    Ok((status, Json(to_room_response(view, &user.user_id))))
}

#[post("/api/v1/rooms", data = "<body>")]
pub async fn create_group_room(
    auth: ChatAuth,
    state: &State<AppState>,
    body: Json<GroupRoomRequest>,
) -> Result<(Status, Json<RoomResponse>), AppError> {
    let user = auth.user()?;
    let input = body.into_inner();
    let mut members = input
        .member_ids
        .into_iter()
        .map(|id| MemberInput { id, name: None })
        .collect::<Vec<_>>();
    members.extend(input.members.into_iter().map(|m| MemberInput {
        id: m.user_id,
        name: m.name,
    }));
    let view = state
        .service
        .create_group_room(&user, &input.name, &members)
        .await?;
    Ok((Status::Created, Json(to_room_response(view, &user.user_id))))
}

#[get("/api/v1/rooms?<limit>")]
pub async fn list_rooms(
    auth: ChatAuth,
    state: &State<AppState>,
    limit: Option<String>,
) -> Result<Json<RoomListResponse>, AppError> {
    let user = auth.user()?;
    let limit = parse_limit(limit)?;
    let views = state.service.list_rooms(&user, limit).await?;
    let items = views
        .into_iter()
        .map(|v| to_room_response(v, &user.user_id))
        .collect();
    Ok(Json(RoomListResponse { items }))
}

#[get("/api/v1/rooms/<id>")]
pub async fn get_room(
    auth: ChatAuth,
    state: &State<AppState>,
    id: &str,
) -> Result<Json<RoomResponse>, AppError> {
    let user = auth.user()?;
    let view = state.service.get_room(&user, id).await?;
    Ok(Json(to_room_response(view, &user.user_id)))
}

#[post("/api/v1/rooms/<id>/members", data = "<body>")]
pub async fn add_members(
    auth: ChatAuth,
    state: &State<AppState>,
    id: &str,
    body: Json<MembersRequest>,
) -> Result<Json<RoomResponse>, AppError> {
    let user = auth.user()?;
    let members = body.into_inner().into_inputs();
    if members.is_empty() {
        return Err(AppError::validation("member_ids atau members wajib diisi"));
    }
    let view = state.service.add_members(&user, id, &members).await?;
    Ok(Json(to_room_response(view, &user.user_id)))
}

#[delete("/api/v1/rooms/<id>/members/<user_id>")]
pub async fn remove_member(
    auth: ChatAuth,
    state: &State<AppState>,
    id: &str,
    user_id: &str,
) -> Result<Json<OkResponse>, AppError> {
    let user = auth.user()?;
    state.service.remove_member(&user, id, user_id).await?;
    Ok(Json(OkResponse { ok: true }))
}

#[get("/api/v1/rooms/<id>/messages?<before>&<limit>")]
pub async fn list_messages(
    auth: ChatAuth,
    state: &State<AppState>,
    id: &str,
    before: Option<String>,
    limit: Option<String>,
) -> Result<Json<MessageListResponse>, AppError> {
    let user = auth.user()?;
    let before = parse_before(before)?;
    let limit = parse_limit(limit)?;
    let page: MessagePage = state
        .service
        .list_messages(&user, id, before, limit)
        .await?;
    let items = page
        .items
        .into_iter()
        .map(|m| to_message_response(m, &user.user_id))
        .collect();
    Ok(Json(MessageListResponse {
        items,
        next_before: page.next_before,
    }))
}

#[derive(FromForm)]
pub struct UploadAttachmentForm<'r> {
    pub file: TempFile<'r>,
}

/// Upload a file to the asset service (gRPC) and return attachment metadata
/// that can be referenced by `code` when sending a message.
#[post("/api/v1/rooms/<id>/attachments", data = "<form>")]
pub async fn upload_attachment(
    auth: ChatAuth,
    state: &State<AppState>,
    id: &str,
    form: Form<UploadAttachmentForm<'_>>,
) -> Result<(Status, Json<AttachmentResponse>), AppError> {
    let user = auth.user()?;
    let form = form.into_inner();
    let filename = form
        .file
        .raw_name()
        .map(|name| name.dangerous_unsafe_unsanitized_raw().as_str().to_string())
        .unwrap_or_else(|| "lampiran".to_string());
    let content_type = form
        .file
        .content_type()
        .map(|c| c.to_string())
        .unwrap_or_default();
    let mut bytes = Vec::with_capacity(form.file.len() as usize);
    {
        let mut reader = form
            .file
            .open()
            .await
            .map_err(|e| AppError::Validation(format!("gagal membaca file lampiran: {e}")))?;
        reader
            .read_to_end(&mut bytes)
            .await
            .map_err(|e| AppError::Validation(format!("gagal membaca file lampiran: {e}")))?;
    }
    let attachment = state
        .service
        .upload_attachment(&user, id, &filename, &content_type, bytes)
        .await?;
    Ok((Status::Created, Json(to_attachment_response(attachment))))
}

#[post("/api/v1/rooms/<id>/messages", data = "<body>")]
pub async fn send_message(
    auth: ChatAuth,
    state: &State<AppState>,
    id: &str,
    body: Json<SendMessageRequest>,
) -> Result<(Status, Json<MessageResponse>), AppError> {
    let user = auth.user()?;
    let input = body.into_inner();
    let attachments = input
        .attachments
        .into_iter()
        .map(|a| AttachmentInput {
            code: a.code,
            url: a.url,
            name: a.name,
            mime: a.mime,
            size: a.size,
        })
        .collect();
    let msg = state
        .service
        .send_message(&user, id, &input.text, attachments)
        .await?;
    Ok((
        Status::Created,
        Json(to_message_response(msg, &user.user_id)),
    ))
}

#[post("/api/v1/rooms/<id>/read")]
pub async fn mark_read(
    auth: ChatAuth,
    state: &State<AppState>,
    id: &str,
) -> Result<Json<OkResponse>, AppError> {
    let user = auth.user()?;
    state.service.mark_read(&user, id).await?;
    Ok(Json(OkResponse { ok: true }))
}

#[delete("/api/v1/messages/<id>")]
pub async fn delete_message(
    auth: ChatAuth,
    state: &State<AppState>,
    id: &str,
) -> Result<Json<OkResponse>, AppError> {
    let user = auth.user()?;
    state.service.delete_message(&user, id).await?;
    Ok(Json(OkResponse { ok: true }))
}

/// Global search across chat rooms and messages for the authenticated user,
/// backed by Meilisearch with organization and room-membership filtering.
#[get("/api/v1/search?<q>&<limit>")]
pub async fn search(
    auth: ChatAuth,
    state: &State<AppState>,
    q: Option<String>,
    limit: Option<String>,
) -> Result<Json<SearchResponse>, AppError> {
    let user = auth.user()?;
    let query = q.unwrap_or_default();
    let limit = parse_limit(limit)?;
    let hits = state.service.search(&user, &query, limit).await?;
    Ok(Json(SearchResponse {
        items: hits.into_iter().map(to_search_hit).collect(),
    }))
}
