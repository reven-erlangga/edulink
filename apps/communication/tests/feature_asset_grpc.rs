//! Feature test for the real protobuf/gRPC integration with the Asset service.
//! Communication talks to an in-process tonic AssetService server using the
//! generated `edulink.asset.v1` contract.

mod common;

use std::sync::Arc;

use communication::build_rocket;
use communication::config::Config;
use communication::features::chat::infrastructure::memory_repository::MemoryChatRepository;
use communication::features::search::MemorySearchGateway;
use communication::integration::asset::GrpcAssetGateway;
use communication::ChatDeps;
use rocket::http::{ContentType, Header, Status};
use rocket::local::asynchronous::Client;
use serde_json::{json, Value};

fn auth(token: &str) -> Header<'static> {
    Header::new("Authorization", format!("Bearer {token}"))
}

#[tokio::test]
async fn uploads_and_resolves_attachments_over_protobuf_grpc() {
    let (grpc_url, state, asset_server) = common::start_asset_stub().await;
    let mut cfg = Config::default();
    cfg.server.http_addr = "127.0.0.1:0".into();
    cfg.auth.jwt_secret = common::SECRET.into();
    cfg.asset.grpc_url = grpc_url;
    cfg.asset.base_url = "http://localhost:8103".into();
    cfg.asset.timeout_secs = 3;

    let gateway = Arc::new(GrpcAssetGateway::connect(&cfg.asset).unwrap());
    let rocket = build_rocket(
        &cfg,
        ChatDeps {
            repository: Arc::new(MemoryChatRepository::new()),
            asset: gateway,
            search: Arc::new(MemorySearchGateway::new()),
        },
    )
    .unwrap();
    let client = Client::tracked(rocket).await.unwrap();
    let alice = common::alice();
    let bob = common::bob();

    // Create direct room.
    let resp = client
        .post("/api/v1/rooms/direct")
        .header(auth(&alice))
        .header(ContentType::JSON)
        .body(json!({ "user_id": common::BOB, "name": "Bob" }).to_string())
        .dispatch()
        .await;
    assert_eq!(resp.status(), Status::Created);
    let room: Value = resp.into_json().await.unwrap();
    let room_id = room["id"].as_str().unwrap().to_string();

    // Upload a file through Communication -> gRPC UploadAsset -> stub.
    let bytes = b"laporan pdf dari grpc";
    let body = common::multipart_body("file", "Laporan.pdf", "application/pdf", bytes);
    let resp = client
        .post(format!("/api/v1/rooms/{room_id}/attachments"))
        .header(auth(&alice))
        .header(ContentType::parse_flexible(&common::multipart_content_type()).unwrap())
        .body(body)
        .dispatch()
        .await;
    assert_eq!(resp.status(), Status::Created);
    let uploaded: Value = resp.into_json().await.unwrap();
    let code = uploaded["code"].as_str().unwrap().to_string();
    assert_eq!(code, "AST-000000000001");
    assert_eq!(
        uploaded["url"],
        format!("http://localhost:8103/api/v1/assets/{code}/content")
    );
    assert_eq!(uploaded["name"], "Laporan.pdf");
    assert_eq!(uploaded["mime"], "application/pdf");
    assert_eq!(uploaded["size"], bytes.len() as i64);
    assert_eq!(state.uploads.load(std::sync::atomic::Ordering::SeqCst), 1);
    assert_eq!(state.stored_bytes(&code).unwrap(), bytes);

    // Send message by code -> gRPC GetAsset resolves metadata.
    let resp = client
        .post(format!("/api/v1/rooms/{room_id}/messages"))
        .header(auth(&alice))
        .header(ContentType::JSON)
        .body(
            json!({
                "text": "lihat lampiran",
                "attachments": [{ "asset_code": code, "name": "abaikan.pdf", "mime": "text/plain", "size": 1 }]
            })
            .to_string(),
        )
        .dispatch()
        .await;
    assert_eq!(resp.status(), Status::Created);
    let msg: Value = resp.into_json().await.unwrap();
    assert_eq!(msg["attachments"][0]["code"], code.as_str());
    assert_eq!(msg["attachments"][0]["url"], uploaded["url"]);
    assert_eq!(msg["attachments"][0]["name"], "Laporan.pdf");
    assert_eq!(msg["attachments"][0]["mime"], "application/pdf");
    assert_eq!(msg["attachments"][0]["size"], bytes.len() as i64);
    assert_eq!(state.gets.load(std::sync::atomic::Ordering::SeqCst), 1);

    // Unknown code maps gRPC NOT_FOUND to validation error.
    let resp = client
        .post(format!("/api/v1/rooms/{room_id}/messages"))
        .header(auth(&bob))
        .header(ContentType::JSON)
        .body(json!({ "text": "x", "attachments": [{ "code": "AST-999999999999" }] }).to_string())
        .dispatch()
        .await;
    assert_eq!(resp.status(), Status::BadRequest);
    let body: Value = resp.into_json().await.unwrap();
    assert_eq!(body["error"]["code"], "VALIDATION_FAILED");

    asset_server.abort();
}
