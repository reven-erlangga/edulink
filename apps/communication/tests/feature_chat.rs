//! Feature tests: full Rocket HTTP stack with the in-memory repository,
//! fake HS256 JWTs, and JSON error catchers.

mod common;

use std::sync::Arc;

use communication::build_rocket;
use communication::config::Config;
use communication::features::chat::infrastructure::memory_repository::MemoryChatRepository;
use communication::features::search::MemorySearchGateway;
use communication::integration::asset::MemoryAssetGateway;
use communication::ChatDeps;
use rocket::http::{ContentType, Header, Status};
use rocket::local::asynchronous::Client;
use serde_json::{json, Value};

fn test_config() -> Config {
    let mut cfg = Config::default();
    cfg.server.http_addr = "127.0.0.1:0".into();
    cfg.auth.jwt_secret = common::SECRET.into();
    cfg
}

async fn test_client() -> (Client, Arc<MemoryChatRepository>) {
    let cfg = test_config();
    let repo = Arc::new(MemoryChatRepository::new());
    let rocket = build_rocket(
        &cfg,
        ChatDeps {
            repository: repo.clone(),
            asset: Arc::new(MemoryAssetGateway::new("http://asset.test")),
            search: Arc::new(MemorySearchGateway::new()),
        },
    )
    .unwrap();
    let client = Client::tracked(rocket).await.unwrap();
    (client, repo)
}

fn auth(token: &str) -> Header<'static> {
    Header::new("Authorization", format!("Bearer {token}"))
}

async fn request(
    client: &Client,
    method: &str,
    path: &str,
    token: Option<&str>,
    body: Option<Value>,
) -> (Status, Value) {
    let mut req = match method {
        "GET" => client.get(path.to_string()),
        "POST" => client.post(path.to_string()),
        "DELETE" => client.delete(path.to_string()),
        other => panic!("unsupported method {other}"),
    };
    if let Some(token) = token {
        req = req.header(auth(token));
    }
    if let Some(body) = body {
        req = req.header(ContentType::JSON).body(body.to_string());
    }
    let response = req.dispatch().await;
    let status = response.status();
    let raw = response.into_string().await.unwrap_or_default();
    let value = serde_json::from_str(&raw).unwrap_or_else(|_| json!({ "raw": raw }));
    (status, value)
}

async fn get(client: &Client, path: &str, token: &str) -> (Status, Value) {
    request(client, "GET", path, Some(token), None).await
}

async fn post(client: &Client, path: &str, token: &str, body: Value) -> (Status, Value) {
    request(client, "POST", path, Some(token), Some(body)).await
}

async fn delete(client: &Client, path: &str, token: &str) -> (Status, Value) {
    request(client, "DELETE", path, Some(token), None).await
}

fn assert_error(status: Status, body: &Value, want_status: Status, want_code: &str) {
    assert_eq!(status, want_status, "body = {body}");
    assert_eq!(body["error"]["code"], want_code, "body = {body}");
    assert!(
        body["error"]["message"]
            .as_str()
            .is_some_and(|m| !m.is_empty()),
        "missing error message: {body}"
    );
}

#[tokio::test]
async fn health_is_public_and_auth_errors_are_json() {
    let (client, _) = test_client().await;

    let (status, body) = request(&client, "GET", "/healthz", None, None).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(body["status"], "ok");

    let (status, body) = request(&client, "GET", "/api/v1/me", None, None).await;
    assert_error(status, &body, Status::Unauthorized, "UNAUTHORIZED");

    let (status, body) = request(&client, "GET", "/api/v1/me", Some("not-a-token"), None).await;
    assert_error(status, &body, Status::Unauthorized, "UNAUTHORIZED");

    let wrong_secret = common::sign_claims(
        &json!({
            "sub": common::ALICE,
            "org_id": common::ORG_A,
            "iss": "edulink",
            "exp": common::unix_now() + 3600,
        }),
        "other-secret",
    );
    let (status, body) = request(&client, "GET", "/api/v1/me", Some(&wrong_secret), None).await;
    assert_error(status, &body, Status::Unauthorized, "UNAUTHORIZED");

    let expired = common::sign_claims(
        &json!({
            "sub": common::ALICE,
            "org_id": common::ORG_A,
            "iss": "edulink",
            "exp": common::unix_now() - 3600,
        }),
        common::SECRET,
    );
    let (status, body) = request(&client, "GET", "/api/v1/me", Some(&expired), None).await;
    assert_error(status, &body, Status::Unauthorized, "UNAUTHORIZED");

    let (status, body) = get(&client, "/api/v1/me", &common::alice()).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(body["user_id"], common::ALICE);
    assert_eq!(body["org_id"], common::ORG_A);
    assert_eq!(body["name"], "Alice");
    assert_eq!(body["role"], "teacher");
}

#[tokio::test]
async fn direct_chat_full_lifecycle() {
    let (client, repo) = test_client().await;
    let alice = common::alice();
    let bob = common::bob();

    // Create direct room (201), then repeat from the other side (200, same id).
    let (status, room) = post(
        &client,
        "/api/v1/rooms/direct",
        &alice,
        json!({ "user_id": common::BOB, "name": "Bob" }),
    )
    .await;
    assert_eq!(status, Status::Created, "body = {room}");
    assert_eq!(room["type"], "direct");
    assert_eq!(room["title"], "Bob");
    assert_eq!(room["members"].as_array().unwrap().len(), 2);
    assert_eq!(room["unread_count"], 0);
    assert!(room["last_message"].is_null());
    let room_id = room["id"].as_str().unwrap().to_string();
    assert_eq!(repo.room_count(), 1);

    let (status, same) = post(
        &client,
        "/api/v1/rooms/direct",
        &bob,
        json!({ "user_id": common::ALICE }),
    )
    .await;
    assert_eq!(status, Status::Ok, "body = {same}");
    assert_eq!(same["id"], room_id);
    assert_eq!(same["title"], "Alice");
    assert_eq!(repo.room_count(), 1);

    // Self room is rejected.
    let (status, body) = post(
        &client,
        "/api/v1/rooms/direct",
        &alice,
        json!({ "user_id": common::ALICE }),
    )
    .await;
    assert_error(status, &body, Status::BadRequest, "VALIDATION_FAILED");

    // Alice lists rooms, sends message; Bob sees unread + preview.
    let (status, list) = get(&client, "/api/v1/rooms", &alice).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(list["items"].as_array().unwrap().len(), 1);

    let (status, msg1) = post(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages"),
        &alice,
        json!({ "text": "  halo Bob  " }),
    )
    .await;
    assert_eq!(status, Status::Created, "body = {msg1}");
    assert_eq!(msg1["body"], "halo Bob");
    assert_eq!(msg1["sender_user_id"], common::ALICE);
    assert_eq!(msg1["sender_name"], "Alice");
    assert_eq!(msg1["sender_role"], "teacher");
    assert_eq!(msg1["mine"], true);
    assert_eq!(msg1["deleted"], false);
    assert_eq!(msg1["attachments"], json!([]));
    let msg1_id = msg1["id"].as_str().unwrap().to_string();

    let (_, bob_rooms) = get(&client, "/api/v1/rooms", &bob).await;
    assert_eq!(bob_rooms["items"][0]["unread_count"], 1);
    assert_eq!(bob_rooms["items"][0]["last_message"]["body"], "halo Bob");
    assert_eq!(
        bob_rooms["items"][0]["last_message"]["sender_name"],
        "Alice"
    );

    let (status, messages) = get(&client, &format!("/api/v1/rooms/{room_id}/messages"), &bob).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(messages["items"].as_array().unwrap().len(), 1);
    assert_eq!(messages["items"][0]["mine"], false);
    assert!(messages["next_before"].is_null());

    // Bob marks read, then replies; Alice gets unread 1.
    let (status, read) = post(
        &client,
        &format!("/api/v1/rooms/{room_id}/read"),
        &bob,
        json!({}),
    )
    .await;
    assert_eq!(status, Status::Ok);
    assert_eq!(read["ok"], true);
    let (_, bob_rooms) = get(&client, "/api/v1/rooms", &bob).await;
    assert_eq!(bob_rooms["items"][0]["unread_count"], 0);

    let (status, msg2) = post(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages"),
        &bob,
        json!({ "body": "hai Alice" }),
    )
    .await;
    assert_eq!(status, Status::Created, "body = {msg2}");
    assert_eq!(msg2["body"], "hai Alice");
    assert_eq!(msg2["sender_name"], "Bob");
    let msg2_id = msg2["id"].as_str().unwrap().to_string();

    let (_, alice_rooms) = get(&client, "/api/v1/rooms", &alice).await;
    assert_eq!(alice_rooms["items"][0]["unread_count"], 1);
    assert_eq!(alice_rooms["items"][0]["last_message"]["body"], "hai Alice");

    // Direct room moderation: Alice cannot delete Bob's message.
    let (status, body) = delete(&client, &format!("/api/v1/messages/{msg2_id}"), &alice).await;
    assert_error(status, &body, Status::Forbidden, "FORBIDDEN");

    // Bob deletes his message; preview falls back to Alice's message.
    let (status, deleted) = delete(&client, &format!("/api/v1/messages/{msg2_id}"), &bob).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(deleted["ok"], true);
    let (_, alice_rooms) = get(&client, "/api/v1/rooms", &alice).await;
    assert_eq!(
        alice_rooms["items"][0]["last_message"]["id"],
        msg1_id.as_str()
    );

    let (_, messages) = get(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages"),
        &alice,
    )
    .await;
    assert_eq!(messages["items"].as_array().unwrap().len(), 1);
    assert_eq!(messages["items"][0]["id"], msg1_id);

    // Deleting again is not found.
    let (status, body) = delete(&client, &format!("/api/v1/messages/{msg2_id}"), &bob).await;
    assert_error(status, &body, Status::NotFound, "NOT_FOUND");
}

#[tokio::test]
async fn messages_paginate_with_before_cursor_and_validate_query() {
    let (client, _) = test_client().await;
    let alice = common::alice();
    let bob = common::bob();
    let (_, room) = post(
        &client,
        "/api/v1/rooms/direct",
        &alice,
        json!({ "user_id": common::BOB }),
    )
    .await;
    let room_id = room["id"].as_str().unwrap();

    let mut ids = Vec::new();
    for i in 1..=4 {
        let (status, msg) = post(
            &client,
            &format!("/api/v1/rooms/{room_id}/messages"),
            &alice,
            json!({ "text": format!("pesan {i}") }),
        )
        .await;
        assert_eq!(status, Status::Created);
        ids.push(msg["id"].as_str().unwrap().to_string());
    }

    let (status, page1) = get(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages?limit=2"),
        &bob,
    )
    .await;
    assert_eq!(status, Status::Ok);
    let items1 = page1["items"].as_array().unwrap();
    assert_eq!(items1.len(), 2);
    assert_eq!(items1[0]["id"], ids[2]);
    assert_eq!(items1[1]["id"], ids[3]);
    let next_before = page1["next_before"].as_str().unwrap().to_string();

    let (status, page2) = get(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages?limit=2&before={next_before}"),
        &bob,
    )
    .await;
    assert_eq!(status, Status::Ok);
    let items2 = page2["items"].as_array().unwrap();
    assert_eq!(items2.len(), 2);
    assert_eq!(items2[0]["id"], ids[0]);
    assert_eq!(items2[1]["id"], ids[1]);
    assert!(page2["next_before"].is_null());

    let (status, body) = get(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages?before=not-a-date"),
        &bob,
    )
    .await;
    assert_error(status, &body, Status::BadRequest, "VALIDATION_FAILED");

    let (status, body) = get(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages?limit=abc"),
        &bob,
    )
    .await;
    assert_error(status, &body, Status::BadRequest, "VALIDATION_FAILED");

    let (status, body) = get(&client, "/api/v1/rooms/not-a-uuid", &bob).await;
    assert_error(status, &body, Status::BadRequest, "VALIDATION_FAILED");
}

#[tokio::test]
async fn group_room_membership_permissions_and_leave() {
    let (client, _) = test_client().await;
    let alice = common::alice();
    let bob = common::bob();
    let carol = common::carol();
    let dave = common::dave();

    let (status, room) = post(
        &client,
        "/api/v1/rooms",
        &alice,
        json!({
            "name": "  Grup Kelas X  ",
            "members": [
                { "user_id": common::BOB, "name": "Bob" },
                { "user_id": common::CAROL }
            ]
        }),
    )
    .await;
    assert_eq!(status, Status::Created, "body = {room}");
    assert_eq!(room["type"], "group");
    assert_eq!(room["name"], "Grup Kelas X");
    assert_eq!(room["title"], "Grup Kelas X");
    assert_eq!(room["members"].as_array().unwrap().len(), 3);
    let room_id = room["id"].as_str().unwrap().to_string();

    // Bob is a member but not the owner -> cannot add members.
    let (status, body) = post(
        &client,
        &format!("/api/v1/rooms/{room_id}/members"),
        &bob,
        json!({ "member_ids": [common::DAVE] }),
    )
    .await;
    assert_error(status, &body, Status::Forbidden, "FORBIDDEN");

    // Owner adds Dave.
    let (status, updated) = post(
        &client,
        &format!("/api/v1/rooms/{room_id}/members"),
        &alice,
        json!({ "members": [{ "user_id": common::DAVE, "name": "Dave" }], "member_ids": [common::DAVE] }),
    )
    .await;
    assert_eq!(status, Status::Ok, "body = {updated}");
    assert_eq!(updated["members"].as_array().unwrap().len(), 4);

    // Dave can read/send; owner can remove Carol.
    let (status, _) = get(&client, &format!("/api/v1/rooms/{room_id}"), &dave).await;
    assert_eq!(status, Status::Ok);
    let (status, _) = delete(
        &client,
        &format!("/api/v1/rooms/{room_id}/members/{}", common::CAROL),
        &alice,
    )
    .await;
    assert_eq!(status, Status::Ok);
    let (status, body) = get(&client, &format!("/api/v1/rooms/{room_id}"), &carol).await;
    assert_error(status, &body, Status::Forbidden, "FORBIDDEN");

    // Owner leaves; ownership transfers to Bob.
    let (status, _) = delete(
        &client,
        &format!("/api/v1/rooms/{room_id}/members/{}", common::ALICE),
        &alice,
    )
    .await;
    assert_eq!(status, Status::Ok);
    let (_, stored) = get(&client, &format!("/api/v1/rooms/{room_id}"), &bob).await;
    assert_eq!(stored["created_by"], common::BOB);

    // Empty group and direct room membership edits are rejected.
    let (status, body) = post(
        &client,
        "/api/v1/rooms",
        &alice,
        json!({ "name": "Kosong", "member_ids": [common::ALICE] }),
    )
    .await;
    assert_error(status, &body, Status::BadRequest, "VALIDATION_FAILED");

    let (_, direct) = post(
        &client,
        "/api/v1/rooms/direct",
        &alice,
        json!({ "user_id": common::BOB }),
    )
    .await;
    let direct_id = direct["id"].as_str().unwrap();
    let (status, body) = delete(
        &client,
        &format!("/api/v1/rooms/{direct_id}/members/{}", common::BOB),
        &alice,
    )
    .await;
    assert_error(status, &body, Status::BadRequest, "VALIDATION_FAILED");
}

#[tokio::test]
async fn attachments_empty_message_and_org_isolation() {
    let (client, _) = test_client().await;
    let alice = common::alice();
    let bob = common::bob();
    let outsider = common::outsider();

    let (_, room) = post(
        &client,
        "/api/v1/rooms/direct",
        &alice,
        json!({ "user_id": common::BOB }),
    )
    .await;
    let room_id = room["id"].as_str().unwrap();

    // Empty message rejected.
    let (status, body) = post(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages"),
        &alice,
        json!({ "text": "   " }),
    )
    .await;
    assert_error(status, &body, Status::BadRequest, "BAD_REQUEST");

    // Out-of-scope org cannot see or access the room.
    let (_, rooms) = get(&client, "/api/v1/rooms", &outsider).await;
    assert_eq!(rooms["items"], json!([]));
    let (status, body) = get(&client, &format!("/api/v1/rooms/{room_id}"), &outsider).await;
    assert_error(status, &body, Status::NotFound, "NOT_FOUND");

    // Attachment validation and clamping.
    let (status, body) = post(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages"),
        &alice,
        json!({ "text": "file", "attachments": [{ "url": "javascript:x", "name": "x" }] }),
    )
    .await;
    assert_error(status, &body, Status::BadRequest, "VALIDATION_FAILED");

    let (status, msg) = post(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages"),
        &alice,
        json!({
            "text": "",
            "attachments": [{
                "url": "https://cdn.test/uploads/chat/file.png",
                "name": "  foto.png ",
                "mime": " IMAGE/PNG ",
                "size": 999999999
            }]
        }),
    )
    .await;
    assert_eq!(status, Status::Created, "body = {msg}");
    assert_eq!(msg["body"], "");
    assert_eq!(msg["attachments"][0]["name"], "foto.png");
    assert_eq!(msg["attachments"][0]["mime"], "image/png");
    assert_eq!(msg["attachments"][0]["size"], 5 * 1024 * 1024);

    let (_, bob_rooms) = get(&client, "/api/v1/rooms", &bob).await;
    assert_eq!(bob_rooms["items"][0]["last_message"]["body"], "[Gambar]");

    // Bob can read the conversation.
    let (status, messages) = get(&client, &format!("/api/v1/rooms/{room_id}/messages"), &bob).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(messages["items"].as_array().unwrap().len(), 1);
}

#[tokio::test]
async fn malformed_json_and_unknown_routes_return_json_errors() {
    let (client, _) = test_client().await;
    let alice = common::alice();

    let response = client
        .post("/api/v1/rooms/direct")
        .header(auth(&alice))
        .header(ContentType::JSON)
        .body("{not valid json")
        .dispatch()
        .await;
    let status = response.status();
    let body: Value = serde_json::from_str(&response.into_string().await.unwrap()).unwrap();
    assert!(
        status == Status::UnprocessableEntity || status == Status::BadRequest,
        "unexpected status {status}"
    );
    assert!(
        body["error"]["code"] == "VALIDATION_FAILED" || body["error"]["code"] == "BAD_REQUEST",
        "body = {body}"
    );

    let (status, body) = get(&client, "/api/v1/does-not-exist", &alice).await;
    assert_error(status, &body, Status::NotFound, "NOT_FOUND");
}

#[tokio::test]
async fn uploads_attachment_through_asset_gateway_and_sends_by_code() {
    let (client, _) = test_client().await;
    let alice = common::alice();
    let bob = common::bob();
    let carol = common::carol();

    let (_, room) = post(
        &client,
        "/api/v1/rooms/direct",
        &alice,
        json!({ "user_id": common::BOB }),
    )
    .await;
    let room_id = room["id"].as_str().unwrap().to_string();

    // Non-member cannot upload to the room.
    let payload = b"%PDF-1.4 isi lampiran";
    let body = common::multipart_body("file", "laporan.pdf", "application/pdf", payload);
    let response = client
        .post(format!("/api/v1/rooms/{room_id}/attachments"))
        .header(auth(&carol))
        .header(ContentType::parse_flexible(&common::multipart_content_type()).unwrap())
        .body(body)
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Forbidden);

    // Member uploads via communication -> in-memory asset gateway.
    let body = common::multipart_body("file", "laporan.pdf", "application/pdf", payload);
    let response = client
        .post(format!("/api/v1/rooms/{room_id}/attachments"))
        .header(auth(&alice))
        .header(ContentType::parse_flexible(&common::multipart_content_type()).unwrap())
        .body(body)
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Created);
    let uploaded: Value = response.into_json().await.unwrap();
    let code = uploaded["code"].as_str().expect("asset code").to_string();
    assert!(code.starts_with("AST-"));
    assert_eq!(
        uploaded["url"],
        format!("http://asset.test/api/v1/assets/{code}/content")
    );
    assert_eq!(uploaded["name"], "laporan.pdf");
    assert_eq!(uploaded["mime"], "application/pdf");
    assert_eq!(uploaded["size"], payload.len() as i64);

    // Send message by asset code; server resolves canonical metadata.
    let (status, msg) = post(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages"),
        &alice,
        json!({
            "text": "ini lampirannya",
            "attachments": [{
                "code": code,
                "url": "https://spoof.test/evil",
                "name": "evil.exe",
                "mime": "application/x-msdownload",
                "size": 1
            }]
        }),
    )
    .await;
    assert_eq!(status, Status::Created, "body = {msg}");
    assert_eq!(msg["attachments"][0]["code"], code.as_str());
    assert_eq!(msg["attachments"][0]["url"], uploaded["url"]);
    assert_eq!(msg["attachments"][0]["name"], "laporan.pdf");
    assert_eq!(msg["attachments"][0]["mime"], "application/pdf");
    assert_eq!(msg["attachments"][0]["size"], payload.len() as i64);

    // Bob sees the attachment metadata and asset code.
    let (status, messages) = get(&client, &format!("/api/v1/rooms/{room_id}/messages"), &bob).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(
        messages["items"][0]["attachments"][0]["code"],
        code.as_str()
    );

    // Unknown asset code is rejected.
    let (status, body) = post(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages"),
        &alice,
        json!({ "text": "x", "attachments": [{ "code": "AST-MISSING" }] }),
    )
    .await;
    assert_error(status, &body, Status::BadRequest, "VALIDATION_FAILED");
}

#[tokio::test]
async fn global_search_is_scoped_by_org_and_membership() {
    let (client, _) = test_client().await;
    let alice = common::alice();
    let bob = common::bob();
    let carol = common::carol();
    let outsider = common::outsider();

    // Direct room + messages.
    let (status, room) = post(
        &client,
        "/api/v1/rooms/direct",
        &alice,
        json!({ "user_id": common::BOB }),
    )
    .await;
    assert_eq!(status, Status::Created, "body = {room}");
    let room_id = room["id"].as_str().unwrap().to_string();
    let (status, msg) = post(
        &client,
        &format!("/api/v1/rooms/{room_id}/messages"),
        &alice,
        json!({ "text": "halo zebraunik dari alice" }),
    )
    .await;
    assert_eq!(status, Status::Created, "body = {msg}");
    let msg_id = msg["id"].as_str().unwrap().to_string();

    // Both members find the message; non-member same org and other org do not.
    for (token, who) in [(&alice, "alice"), (&bob, "bob")] {
        let (status, body) = get(&client, "/api/v1/search?q=zebraunik", token).await;
        assert_eq!(status, Status::Ok, "{who} body = {body}");
        let items = body["items"].as_array().unwrap();
        assert_eq!(items.len(), 1, "{who} items = {items:?}");
        assert_eq!(items[0]["id"], msg_id);
        assert_eq!(items[0]["kind"], "message");
        assert_eq!(items[0]["room_id"], room_id);
        assert_eq!(items[0]["title"], "Alice");
        assert_eq!(items[0]["body"], "halo zebraunik dari alice");
        assert_eq!(items[0]["sender_id"], common::ALICE);
    }
    let (status, body) = get(&client, "/api/v1/search?q=zebraunik", &carol).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(body["items"], json!([]));
    let (status, body) = get(&client, "/api/v1/search?q=zebraunik", &outsider).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(body["items"], json!([]));

    // Group room searchable by name once created; added members can search
    // messages sent before they joined (reindex on membership change).
    let (status, group) = post(
        &client,
        "/api/v1/rooms",
        &alice,
        json!({ "name": "Grup Kelinci", "member_ids": [common::BOB] }),
    )
    .await;
    assert_eq!(status, Status::Created, "body = {group}");
    let group_id = group["id"].as_str().unwrap().to_string();
    let (status, gmsg) = post(
        &client,
        &format!("/api/v1/rooms/{group_id}/messages"),
        &alice,
        json!({ "text": "rahasia kelinci" }),
    )
    .await;
    assert_eq!(status, Status::Created, "body = {gmsg}");
    let (status, rooms) = get(&client, "/api/v1/search?q=kelinci", &alice).await;
    assert_eq!(status, Status::Ok);
    assert!(rooms["items"]
        .as_array()
        .unwrap()
        .iter()
        .any(|h| h["kind"] == "room"
            && h["id"] == group_id.as_str()
            && h["title"] == "Grup Kelinci"));
    let (_, carol_before) = get(&client, "/api/v1/search?q=kelinci", &carol).await;
    assert_eq!(carol_before["items"], json!([]));

    let (status, _) = post(
        &client,
        &format!("/api/v1/rooms/{group_id}/members"),
        &alice,
        json!({ "member_ids": [common::CAROL] }),
    )
    .await;
    assert_eq!(status, Status::Ok);
    let (status, carol_after) = get(&client, "/api/v1/search?q=kelinci", &carol).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(carol_after["items"].as_array().unwrap().len(), 2);

    // Deleted message disappears from search.
    let (status, _) = delete(&client, &format!("/api/v1/messages/{msg_id}"), &alice).await;
    assert_eq!(status, Status::Ok);
    let (status, after_delete) = get(&client, "/api/v1/search?q=zebraunik", &alice).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(after_delete["items"], json!([]));

    // Query validation and limits.
    let (status, body) = get(&client, "/api/v1/search?q=", &alice).await;
    assert_error(status, &body, Status::BadRequest, "VALIDATION_FAILED");
    let (status, body) = get(&client, "/api/v1/search?q=a", &alice).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(body["items"], json!([]));
    let (status, body) = get(&client, "/api/v1/search?q=kelinci&limit=abc", &alice).await;
    assert_error(status, &body, Status::BadRequest, "VALIDATION_FAILED");
    let (status, body) = get(&client, "/api/v1/search?q=kelinci&limit=1", &alice).await;
    assert_eq!(status, Status::Ok);
    assert_eq!(body["items"].as_array().unwrap().len(), 1);
}
