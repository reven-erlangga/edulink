//! End-to-end test against a real MongoDB instance and a real Rocket server.
//!
//! Run with:
//!   COMM_E2E=1 cargo test --test integration_chat -- --nocapture
//!
//! Environment overrides:
//!   COMM_E2E_MONGO_URI (default mongodb://comm:comm@127.0.0.1:27019/?authSource=admin)
//!   COMM_E2E_MONGO_DB  (default edulink_communication_e2e)
//!   COMM_E2E_MEILI_URL (default http://127.0.0.1:7700)
//!   COMM_E2E_MEILI_KEY (default dev-only-meili-master-key-change-me)
//!   COMM_E2E_MEILI_INDEX (default edulink_communication_e2e)
//!
//! Without `COMM_E2E=1` the test skips so `cargo test` stays hermetic.

mod common;

use std::net::TcpListener;
use std::time::Duration;

use communication::build_from_config;
use communication::config::Config;
use mongodb::bson::{doc, Document};
use mongodb::Client as MongoClient;
use reqwest::multipart;
use reqwest::Method;
use serde_json::{json, Value};

fn env_or(key: &str, default: &str) -> String {
    std::env::var(key).unwrap_or_else(|_| default.to_string())
}

fn free_port() -> u16 {
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    listener.local_addr().unwrap().port()
}

fn integration_config(port: u16, uri: &str, db: &str) -> Config {
    let mut cfg = Config::default();
    cfg.server.http_addr = format!("127.0.0.1:{port}");
    cfg.mongo.uri = uri.to_string();
    cfg.mongo.db = db.to_string();
    cfg.auth.jwt_secret = common::SECRET.into();
    cfg.search.meili_url = env_or("COMM_E2E_MEILI_URL", "http://127.0.0.1:7700");
    cfg.search.meili_key = env_or("COMM_E2E_MEILI_KEY", "dev-only-meili-master-key-change-me");
    cfg.search.meili_index = env_or("COMM_E2E_MEILI_INDEX", "edulink_communication_e2e");
    cfg.search.timeout_secs = 3;
    cfg
}

async fn wait_ready(client: &reqwest::Client, base: &str) {
    for _ in 0..100 {
        if let Ok(resp) = client.get(format!("{base}/healthz")).send().await {
            if resp.status().is_success() {
                return;
            }
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    panic!("communication service did not become ready at {base}");
}

async fn call(
    client: &reqwest::Client,
    base: &str,
    method: Method,
    path: &str,
    token: Option<&str>,
    body: Option<Value>,
) -> (u16, Value) {
    let mut req = client.request(method, format!("{base}{path}"));
    if let Some(token) = token {
        req = req.bearer_auth(token);
    }
    if let Some(body) = body {
        req = req.json(&body);
    }
    let resp = req.send().await.expect("http request");
    let status = resp.status().as_u16();
    let value = resp.json::<Value>().await.unwrap_or(Value::Null);
    (status, value)
}

fn doc_keys(doc: &Document) -> Vec<String> {
    doc.keys().map(|k| k.to_string()).collect()
}

fn assert_no_keys(doc: &Document, forbidden: &[&str]) {
    let keys = doc_keys(doc);
    for key in forbidden {
        assert!(
            !keys.iter().any(|k| k == key),
            "unexpected multi-syllable field {key} in {keys:?}"
        );
    }
}

#[tokio::test]
async fn integration_chat_through_real_rocket_and_mongodb() {
    if std::env::var("COMM_E2E").as_deref() != Ok("1") {
        eprintln!("skipping e2e test: set COMM_E2E=1 with MongoDB running");
        return;
    }

    let uri = env_or(
        "COMM_E2E_MONGO_URI",
        "mongodb://comm:comm@127.0.0.1:27019/?authSource=admin",
    );
    let db_name = env_or("COMM_E2E_MONGO_DB", "edulink_communication_e2e");

    let admin = MongoClient::with_uri_str(&uri)
        .await
        .expect("connect mongo for e2e setup");
    let db = admin.database(&db_name);
    let _ = db.drop().await;

    // Reset the Meilisearch index used by this E2E run.
    let meili_url = env_or("COMM_E2E_MEILI_URL", "http://127.0.0.1:7700");
    let meili_key = env_or("COMM_E2E_MEILI_KEY", "dev-only-meili-master-key-change-me");
    let meili_index = env_or("COMM_E2E_MEILI_INDEX", "edulink_communication_e2e");
    let setup_http = reqwest::Client::new();
    for _ in 0..100 {
        if let Ok(resp) = setup_http
            .get(format!("{}/health", meili_url.trim_end_matches('/')))
            .send()
            .await
        {
            if resp.status().is_success() {
                break;
            }
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    let _ = setup_http
        .delete(format!(
            "{}/indexes/{}",
            meili_url.trim_end_matches('/'),
            meili_index
        ))
        .bearer_auth(&meili_key)
        .send()
        .await;

    let (asset_grpc_url, asset_state, asset_stub) = common::start_asset_stub().await;

    let port = free_port();
    let base = format!("http://127.0.0.1:{port}");
    let mut cfg = integration_config(port, &uri, &db_name);
    cfg.asset.grpc_url = asset_grpc_url.clone();
    cfg.asset.base_url = "http://localhost:8103".into();
    cfg.asset.timeout_secs = 3;
    let rocket = build_from_config(&cfg)
        .await
        .expect("build service against real MongoDB");
    let server = tokio::spawn(async move {
        let _ = rocket.launch().await;
    });

    let http = reqwest::Client::builder()
        .timeout(Duration::from_secs(20))
        .build()
        .unwrap();
    wait_ready(&http, &base).await;

    let alice = common::alice();
    let bob = common::bob();
    let carol = common::carol();
    let dave = common::dave();
    let outsider = common::outsider();

    // Auth guard + identity.
    let (status, body) = call(&http, &base, Method::GET, "/api/v1/me", None, None).await;
    assert_eq!(status, 401, "body = {body}");
    assert_eq!(body["error"]["code"], "UNAUTHORIZED");
    let (status, me) = call(&http, &base, Method::GET, "/api/v1/me", Some(&alice), None).await;
    assert_eq!(status, 200);
    assert_eq!(me["user_id"], common::ALICE);
    assert_eq!(me["org_id"], common::ORG_A);

    // Direct room: create, idempotent repeat, persisted in Mongo `room`.
    let (status, room) = call(
        &http,
        &base,
        Method::POST,
        "/api/v1/rooms/direct",
        Some(&alice),
        Some(json!({ "user_id": common::BOB, "name": "Bob" })),
    )
    .await;
    assert_eq!(status, 201, "body = {room}");
    let room_id = room["id"].as_str().unwrap().to_string();
    let (status, same) = call(
        &http,
        &base,
        Method::POST,
        "/api/v1/rooms/direct",
        Some(&bob),
        Some(json!({ "user_id": common::ALICE })),
    )
    .await;
    assert_eq!(status, 200, "body = {same}");
    assert_eq!(same["id"], room_id);

    let rooms_coll = db.collection::<Document>("room");
    let room_doc = rooms_coll
        .find_one(doc! { "_id": &room_id })
        .await
        .unwrap()
        .expect("room doc persisted");
    for key in [
        "_id", "org", "type", "name", "key", "mem", "by", "at", "upd",
    ] {
        assert!(room_doc.contains_key(key), "room doc missing {key}");
    }
    assert_no_keys(
        &room_doc,
        &[
            "organization_id",
            "room_type",
            "members",
            "created_at",
            "updated_at",
        ],
    );
    assert_eq!(room_doc.get_str("type").unwrap(), "direct");
    let mem = room_doc.get_array("mem").unwrap();
    assert_eq!(mem.len(), 2);
    let member_doc = mem[0].as_document().unwrap();
    assert_no_keys(member_doc, &["user_id", "joined_at", "photo_url"]);
    for key in ["id", "name", "role", "at"] {
        assert!(member_doc.contains_key(key), "member doc missing {key}");
    }

    // Send message with attachment; verify `msg` document and `room.last`.
    let (status, msg1) = call(
        &http,
        &base,
        Method::POST,
        &format!("/api/v1/rooms/{room_id}/messages"),
        Some(&alice),
        Some(json!({
            "text": "  halo dari e2e  ",
            "attachments": [{
                "url": "https://cdn.test/uploads/chat/e2e.png",
                "name": " e2e.png ",
                "mime": " IMAGE/PNG ",
                "size": 1234
            }]
        })),
    )
    .await;
    assert_eq!(status, 201, "body = {msg1}");
    assert_eq!(msg1["body"], "halo dari e2e");
    assert_eq!(msg1["mine"], true);
    let msg1_id = msg1["id"].as_str().unwrap().to_string();

    let msgs_coll = db.collection::<Document>("msg");
    let msg_doc = msgs_coll
        .find_one(doc! { "_id": &msg1_id })
        .await
        .unwrap()
        .expect("message doc persisted");
    for key in [
        "_id", "org", "room", "by", "name", "role", "text", "att", "at",
    ] {
        assert!(msg_doc.contains_key(key), "msg doc missing {key}");
    }
    assert_no_keys(
        &msg_doc,
        &[
            "body",
            "room_id",
            "sender_user_id",
            "created_at",
            "attachments",
        ],
    );
    assert_eq!(msg_doc.get_str("text").unwrap(), "halo dari e2e");
    let att = msg_doc.get_array("att").unwrap();
    let att_doc = att[0].as_document().unwrap();
    for key in ["id", "url", "name", "mime", "size"] {
        assert!(att_doc.contains_key(key), "attachment doc missing {key}");
    }
    assert_no_keys(att_doc, &["size_bytes", "created_at"]);

    let room_doc = rooms_coll
        .find_one(doc! { "_id": &room_id })
        .await
        .unwrap()
        .unwrap();
    let last = room_doc.get_document("last").unwrap();
    assert_eq!(last.get_str("text").unwrap(), "halo dari e2e");
    for key in ["id", "by", "name", "text", "at"] {
        assert!(last.contains_key(key), "last doc missing {key}");
    }

    // Bob sees unread + preview, reads, and read state is stored in `read`.
    let (status, bob_rooms) =
        call(&http, &base, Method::GET, "/api/v1/rooms", Some(&bob), None).await;
    assert_eq!(status, 200);
    assert_eq!(bob_rooms["items"][0]["unread_count"], 1);
    assert_eq!(
        bob_rooms["items"][0]["last_message"]["body"],
        "halo dari e2e"
    );

    let (status, read) = call(
        &http,
        &base,
        Method::POST,
        &format!("/api/v1/rooms/{room_id}/read"),
        Some(&bob),
        Some(json!({})),
    )
    .await;
    assert_eq!(status, 200, "body = {read}");
    let read_doc = db
        .collection::<Document>("read")
        .find_one(doc! { "_id": format!("{room_id}:{}", common::BOB) })
        .await
        .unwrap()
        .expect("read doc persisted");
    for key in ["_id", "org", "room", "by", "at"] {
        assert!(read_doc.contains_key(key), "read doc missing {key}");
    }
    assert_no_keys(&read_doc, &["user_id", "last_read_at"]);
    let (_, bob_rooms) = call(&http, &base, Method::GET, "/api/v1/rooms", Some(&bob), None).await;
    assert_eq!(bob_rooms["items"][0]["unread_count"], 0);

    // Bob replies; Alice unread; pagination and delete.
    let (status, msg2) = call(
        &http,
        &base,
        Method::POST,
        &format!("/api/v1/rooms/{room_id}/messages"),
        Some(&bob),
        Some(json!({ "text": "balasan Bob" })),
    )
    .await;
    assert_eq!(status, 201, "body = {msg2}");
    let msg2_id = msg2["id"].as_str().unwrap().to_string();

    let (status, msg3) = call(
        &http,
        &base,
        Method::POST,
        &format!("/api/v1/rooms/{room_id}/messages"),
        Some(&alice),
        Some(json!({ "text": "pesan ketiga" })),
    )
    .await;
    assert_eq!(status, 201, "body = {msg3}");

    // Global search via real Meilisearch: member sees the message, other org does not.
    let (status, found) = call(
        &http,
        &base,
        Method::GET,
        "/api/v1/search?q=halo%20dari%20e2e",
        Some(&alice),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {found}");
    let items = found["items"].as_array().unwrap();
    assert!(
        items.iter().any(|h| h["id"] == msg1_id.as_str()
            && h["kind"] == "message"
            && h["title"] == "Alice"
            && h["body"] == "halo dari e2e"),
        "search results = {items:?}"
    );
    let (status, bob_found) = call(
        &http,
        &base,
        Method::GET,
        "/api/v1/search?q=halo%20dari%20e2e",
        Some(&bob),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {bob_found}");
    assert!(bob_found["items"]
        .as_array()
        .unwrap()
        .iter()
        .any(|h| h["id"] == msg1_id.as_str()));
    let (status, outsider_found) = call(
        &http,
        &base,
        Method::GET,
        "/api/v1/search?q=halo%20dari%20e2e",
        Some(&outsider),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {outsider_found}");
    assert_eq!(outsider_found["items"], json!([]));

    let (_, alice_rooms) = call(
        &http,
        &base,
        Method::GET,
        "/api/v1/rooms",
        Some(&alice),
        None,
    )
    .await;
    assert_eq!(alice_rooms["items"][0]["unread_count"], 1);

    let (status, page1) = call(
        &http,
        &base,
        Method::GET,
        &format!("/api/v1/rooms/{room_id}/messages?limit=2"),
        Some(&alice),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {page1}");
    let items1 = page1["items"].as_array().unwrap();
    assert_eq!(items1.len(), 2);
    assert_eq!(items1[1]["body"], "pesan ketiga");
    let cursor = page1["next_before"].as_str().unwrap().to_string();
    let (_, page2) = call(
        &http,
        &base,
        Method::GET,
        &format!("/api/v1/rooms/{room_id}/messages?limit=2&before={cursor}"),
        Some(&alice),
        None,
    )
    .await;
    assert_eq!(page2["items"].as_array().unwrap().len(), 1);
    assert_eq!(page2["items"][0]["body"], "halo dari e2e");

    // Bob deletes his own message; `del` is persisted and list excludes it.
    let (status, body) = call(
        &http,
        &base,
        Method::DELETE,
        &format!("/api/v1/messages/{msg2_id}"),
        Some(&alice),
        None,
    )
    .await;
    assert_eq!(status, 403, "body = {body}");
    let (status, deleted) = call(
        &http,
        &base,
        Method::DELETE,
        &format!("/api/v1/messages/{msg2_id}"),
        Some(&bob),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {deleted}");
    let deleted_doc = msgs_coll
        .find_one(doc! { "_id": &msg2_id })
        .await
        .unwrap()
        .unwrap();
    assert!(
        deleted_doc.contains_key("del"),
        "soft delete marker missing"
    );

    let (status, deleted_search) = call(
        &http,
        &base,
        Method::GET,
        "/api/v1/search?q=balasan",
        Some(&bob),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {deleted_search}");
    assert_eq!(deleted_search["items"], json!([]));

    // Group room: create, add, remove, leave; Mongo membership updates.
    let (status, group) = call(
        &http,
        &base,
        Method::POST,
        "/api/v1/rooms",
        Some(&alice),
        Some(json!({
            "name": "Grup E2E",
            "members": [{ "user_id": common::BOB, "name": "Bob" }]
        })),
    )
    .await;
    assert_eq!(status, 201, "body = {group}");
    let group_id = group["id"].as_str().unwrap().to_string();
    let (status, added) = call(
        &http,
        &base,
        Method::POST,
        &format!("/api/v1/rooms/{group_id}/members"),
        Some(&alice),
        Some(json!({ "member_ids": [common::CAROL, common::DAVE] })),
    )
    .await;
    assert_eq!(status, 200, "body = {added}");
    assert_eq!(added["members"].as_array().unwrap().len(), 4);
    let (status, dave_view) = call(
        &http,
        &base,
        Method::GET,
        &format!("/api/v1/rooms/{group_id}"),
        Some(&dave),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {dave_view}");
    assert_eq!(dave_view["members"].as_array().unwrap().len(), 4);

    // Upload a group attachment through Communication -> Asset gRPC stub,
    // then send a message referencing the returned asset code.
    let form = multipart::Form::new().part(
        "file",
        multipart::Part::bytes(b"laporan e2e lewat proto".to_vec())
            .file_name("laporan-e2e.pdf")
            .mime_str("application/pdf")
            .unwrap(),
    );
    let resp = http
        .post(format!("{base}/api/v1/rooms/{group_id}/attachments"))
        .bearer_auth(&alice)
        .multipart(form)
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), reqwest::StatusCode::CREATED);
    let uploaded: Value = resp.json().await.unwrap();
    let att_code = uploaded["code"].as_str().unwrap().to_string();
    assert_eq!(uploaded["name"], "laporan-e2e.pdf");
    assert_eq!(uploaded["mime"], "application/pdf");
    assert_eq!(
        uploaded["url"],
        format!("http://localhost:8103/api/v1/assets/{att_code}/content")
    );
    assert_eq!(
        asset_state
            .uploads
            .load(std::sync::atomic::Ordering::SeqCst),
        1
    );
    assert_eq!(
        asset_state.stored_bytes(&att_code).unwrap(),
        b"laporan e2e lewat proto"
    );

    let (status, group_msg) = call(
        &http,
        &base,
        Method::POST,
        &format!("/api/v1/rooms/{group_id}/messages"),
        Some(&alice),
        Some(json!({
            "text": "lampiran grup",
            "attachments": [{ "code": att_code }]
        })),
    )
    .await;
    assert_eq!(status, 201, "body = {group_msg}");
    assert_eq!(group_msg["attachments"][0]["code"], att_code.as_str());
    assert_eq!(group_msg["attachments"][0]["name"], "laporan-e2e.pdf");
    assert_eq!(
        asset_state.gets.load(std::sync::atomic::Ordering::SeqCst),
        1
    );
    let group_msg_id = group_msg["id"].as_str().unwrap();
    let group_msg_doc = msgs_coll
        .find_one(doc! { "_id": group_msg_id })
        .await
        .unwrap()
        .expect("group message persisted");
    let att_doc = group_msg_doc.get_array("att").unwrap()[0]
        .as_document()
        .unwrap();
    assert_eq!(att_doc.get_str("code").unwrap(), att_code);
    assert_eq!(
        att_doc.get_str("url").unwrap(),
        format!("http://localhost:8103/api/v1/assets/{att_code}/content")
    );
    assert_eq!(att_doc.get_i64("size").unwrap(), 23);

    // Group room title and message are searchable for members.
    let (status, group_search) = call(
        &http,
        &base,
        Method::GET,
        "/api/v1/search?q=Grup%20E2E",
        Some(&dave),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {group_search}");
    assert!(group_search["items"]
        .as_array()
        .unwrap()
        .iter()
        .any(|h| h["kind"] == "room" && h["id"] == group_id.as_str()));
    let (status, att_search) = call(
        &http,
        &base,
        Method::GET,
        "/api/v1/search?q=lampiran",
        Some(&carol),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {att_search}");
    assert!(att_search["items"]
        .as_array()
        .unwrap()
        .iter()
        .any(|h| h["id"] == group_msg_id));

    let (status, removed) = call(
        &http,
        &base,
        Method::DELETE,
        &format!("/api/v1/rooms/{group_id}/members/{}", common::CAROL),
        Some(&alice),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {removed}");
    let (status, body) = call(
        &http,
        &base,
        Method::GET,
        &format!("/api/v1/rooms/{group_id}"),
        Some(&carol),
        None,
    )
    .await;
    assert_eq!(status, 403, "body = {body}");

    let (status, removed_search) = call(
        &http,
        &base,
        Method::GET,
        "/api/v1/search?q=Grup%20E2E",
        Some(&carol),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {removed_search}");
    assert_eq!(removed_search["items"], json!([]));

    // Owner leaves; Bob becomes owner (persisted).
    let (status, _) = call(
        &http,
        &base,
        Method::DELETE,
        &format!("/api/v1/rooms/{group_id}/members/{}", common::ALICE),
        Some(&alice),
        None,
    )
    .await;
    assert_eq!(status, 200);
    let (_, stored) = call(
        &http,
        &base,
        Method::GET,
        &format!("/api/v1/rooms/{group_id}"),
        Some(&bob),
        None,
    )
    .await;
    assert_eq!(stored["created_by"], common::BOB);
    let group_doc = rooms_coll
        .find_one(doc! { "_id": &group_id })
        .await
        .unwrap()
        .unwrap();
    assert_eq!(group_doc.get_str("by").unwrap(), common::BOB);
    assert_eq!(group_doc.get_str("type").unwrap(), "group");

    // Cross-org isolation.
    let (_, outsider_rooms) = call(
        &http,
        &base,
        Method::GET,
        "/api/v1/rooms",
        Some(&outsider),
        None,
    )
    .await;
    assert_eq!(outsider_rooms["items"], json!([]));
    let (status, body) = call(
        &http,
        &base,
        Method::GET,
        &format!("/api/v1/rooms/{room_id}"),
        Some(&outsider),
        None,
    )
    .await;
    assert_eq!(status, 404, "body = {body}");

    // Restart the service on a new port against the same Mongo DB: data survives.
    server.abort();
    let port2 = free_port();
    let base2 = format!("http://127.0.0.1:{port2}");
    let mut cfg2 = integration_config(port2, &uri, &db_name);
    cfg2.asset.grpc_url = asset_grpc_url;
    cfg2.asset.base_url = "http://localhost:8103".into();
    cfg2.asset.timeout_secs = 3;
    let rocket2 = build_from_config(&cfg2)
        .await
        .expect("rebuild service against same MongoDB");
    let server2 = tokio::spawn(async move {
        let _ = rocket2.launch().await;
    });
    wait_ready(&http, &base2).await;

    let (status, rooms_after) = call(
        &http,
        &base2,
        Method::GET,
        "/api/v1/rooms",
        Some(&alice),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {rooms_after}");
    // Alice left the group, so she only sees the direct room; Bob sees both.
    assert_eq!(rooms_after["items"].as_array().unwrap().len(), 1);
    let (status, bob_rooms_after) = call(
        &http,
        &base2,
        Method::GET,
        "/api/v1/rooms",
        Some(&bob),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {bob_rooms_after}");
    assert_eq!(bob_rooms_after["items"].as_array().unwrap().len(), 2);
    let (status, messages_after) = call(
        &http,
        &base2,
        Method::GET,
        &format!("/api/v1/rooms/{room_id}/messages"),
        Some(&bob),
        None,
    )
    .await;
    assert_eq!(status, 200, "body = {messages_after}");
    assert_eq!(messages_after["items"].as_array().unwrap().len(), 2);

    server2.abort();
    asset_stub.abort();
    let _ = db.drop().await;
}
