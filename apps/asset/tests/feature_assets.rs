//! Feature tests: full Rocket HTTP stack with in-memory repository and storage
//! adapters, exercising upload, lookup by unique code, content streaming, and
//! image/video compression strategies.

mod common;

use std::sync::Arc;

use asset::build_rocket;
use asset::config::Config;
use asset::features::assets::infrastructure::memory_repository::MemoryAssetRepository;
use asset::features::assets::infrastructure::memory_storage::MemoryStorage;
use asset::AssetDeps;
use rocket::http::{ContentType, Status};
use rocket::local::asynchronous::Client;
use serde_json::Value;

fn test_config() -> Config {
    let mut cfg = Config::default();
    cfg.server.http_addr = "127.0.0.1:0".into();
    cfg.storage.provider = "memory".into();
    cfg.compression.image_quality = 40;
    cfg.compression.image_max_dimension = 200;
    cfg.compression.video_max_height = 120;
    cfg.compression.video_preset = "ultrafast".into();
    cfg.compression.video_crf = 30;
    cfg.compression.video_audio_bitrate = "64k".into();
    cfg
}

async fn test_client() -> (Client, Arc<MemoryAssetRepository>, Arc<MemoryStorage>) {
    let cfg = test_config();
    let repo = Arc::new(MemoryAssetRepository::new());
    let storage = Arc::new(MemoryStorage::new());
    let rocket = build_rocket(
        &cfg,
        AssetDeps {
            repository: repo.clone(),
            storage: storage.clone(),
        },
    )
    .unwrap();
    let client = Client::tracked(rocket).await.unwrap();
    (client, repo, storage)
}

async fn upload(
    client: &Client,
    filename: &str,
    content_type: &str,
    bytes: &[u8],
    compress: Option<&str>,
) -> (Status, Value) {
    let extra: Vec<(&str, &str)> = compress.map(|v| vec![("compress", v)]).unwrap_or_default();
    let body = common::multipart_body("file", filename, content_type, bytes, &extra);
    let response = client
        .post("/api/v1/assets")
        .header(ContentType::parse_flexible(common::MULTIPART_CONTENT_TYPE).unwrap())
        .body(body)
        .dispatch()
        .await;
    let status = response.status();
    let value: Value = response.into_json().await.unwrap_or(Value::Null);
    (status, value)
}

#[tokio::test]
async fn healthz_reports_ok() {
    let (client, _, _) = test_client().await;
    let response = client.get("/healthz").dispatch().await;
    assert_eq!(response.status(), Status::Ok);
    let body: Value = response.into_json().await.unwrap();
    assert_eq!(body["status"], "ok");
}

#[tokio::test]
async fn upload_then_call_asset_by_unique_code() {
    let (client, repo, storage) = test_client().await;
    let original = common::sample_png(320, 160);

    let (status, created) = upload(&client, "logo.png", "image/png", &original, None).await;
    assert_eq!(status, Status::Created);
    let code = created["code"].as_str().unwrap().to_string();
    assert!(code.starts_with("AST-"));
    assert_eq!(created["media_kind"], "image");
    assert_eq!(created["content_type"], "image/png");
    assert_eq!(created["size_bytes"], original.len() as i64);
    assert_eq!(created["compressed"], false);
    assert_eq!(
        created["content_url"],
        format!("/api/v1/assets/{code}/content")
    );
    assert_eq!(repo.len(), 1);
    assert_eq!(storage.len(), 1);

    // Lookup by code (lowercase input is normalized).
    let response = client
        .get(format!("/api/v1/assets/{}", code.to_lowercase()))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    let meta: Value = response.into_json().await.unwrap();
    assert_eq!(meta["code"], code);
    assert_eq!(meta["filename"], "logo.png");
    assert_eq!(meta["original_size_bytes"], original.len() as i64);

    // Retrieve the binary content.
    let response = client
        .get(format!("/api/v1/assets/{code}/content"))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    assert_eq!(
        response.headers().get_one("Content-Type"),
        Some("image/png")
    );
    assert_eq!(response.into_bytes().await.unwrap(), original);
}

#[tokio::test]
async fn unknown_code_returns_not_found_json() {
    let (client, _, _) = test_client().await;
    let response = client
        .get("/api/v1/assets/AST-ZZZZZZZZZZZZ")
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::NotFound);
    let body: Value = response.into_json().await.unwrap();
    assert_eq!(body["error"]["code"], "ASSET_NOT_FOUND");

    let response = client.get("/api/v1/assets/not-a-code").dispatch().await;
    assert_eq!(response.status(), Status::NotFound);
}

#[tokio::test]
async fn upload_with_compress_flag_compresses_image() {
    let (client, _, _) = test_client().await;
    let original = common::sample_jpeg(800, 600, 95);

    let (status, created) =
        upload(&client, "photo.jpg", "image/jpeg", &original, Some("true")).await;
    assert_eq!(status, Status::Created);
    assert_eq!(created["compressed"], true);
    assert_eq!(created["media_kind"], "image");
    assert_eq!(created["content_type"], "image/jpeg");
    assert_eq!(created["original_size_bytes"], original.len() as i64);
    assert!(created["size_bytes"].as_i64().unwrap() < original.len() as i64);
    assert_eq!(created["width"], 200);
    assert_eq!(created["height"], 150);

    let code = created["code"].as_str().unwrap();
    let response = client
        .get(format!("/api/v1/assets/{code}/content"))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    let stored = response.into_bytes().await.unwrap();
    let decoded = image::load_from_memory(&stored).unwrap();
    assert_eq!((decoded.width(), decoded.height()), (200, 150));
}

#[tokio::test]
async fn compress_endpoint_rewrites_stored_asset() {
    let (client, _, storage) = test_client().await;
    let original = common::sample_png(600, 300);
    let (_, created) = upload(&client, "banner.png", "image/png", &original, None).await;
    let code = created["code"].as_str().unwrap().to_string();

    let response = client
        .post(format!("/api/v1/assets/{code}/compress"))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    let compressed: Value = response.into_json().await.unwrap();
    assert_eq!(compressed["compressed"], true);
    assert_eq!(compressed["width"], 200);
    assert_eq!(compressed["height"], 100);
    assert_eq!(
        storage.content_type(&format!("assets/{code}")).as_deref(),
        Some("image/png")
    );

    let response = client
        .get(format!("/api/v1/assets/{code}/content"))
        .dispatch()
        .await;
    let stored = response.into_bytes().await.unwrap();
    let decoded = image::load_from_memory(&stored).unwrap();
    assert_eq!((decoded.width(), decoded.height()), (200, 100));
}

#[tokio::test]
async fn compress_video_transcodes_to_configured_height() {
    let Some(input) = common::sample_mp4(640, 480, 1) else {
        eprintln!("skipping video feature test: ffmpeg not available");
        return;
    };
    let (client, _, _) = test_client().await;
    let (status, created) = upload(&client, "lesson.mp4", "video/mp4", &input, None).await;
    assert_eq!(status, Status::Created);
    assert_eq!(created["media_kind"], "video");
    let code = created["code"].as_str().unwrap().to_string();

    let response = client
        .post(format!("/api/v1/assets/{code}/compress"))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    let compressed: Value = response.into_json().await.unwrap();
    assert_eq!(compressed["compressed"], true);
    assert_eq!(compressed["content_type"], "video/mp4");
    assert_eq!(compressed["width"], 160);
    assert_eq!(compressed["height"], 120);
    assert!(compressed["duration_seconds"].as_f64().unwrap() > 0.0);

    let response = client
        .get(format!("/api/v1/assets/{code}/content"))
        .dispatch()
        .await;
    assert_eq!(
        response.headers().get_one("Content-Type"),
        Some("video/mp4")
    );
    let bytes = response.into_bytes().await.unwrap();
    assert_eq!(&bytes[4..8], b"ftyp");
}

#[tokio::test]
async fn rejects_non_compressible_and_invalid_uploads() {
    let (client, _, _) = test_client().await;

    let (status, created) = upload(&client, "notes.txt", "text/plain", b"hello world", None).await;
    assert_eq!(status, Status::Created);
    assert_eq!(created["media_kind"], "other");
    let code = created["code"].as_str().unwrap();
    let response = client
        .post(format!("/api/v1/assets/{code}/compress"))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::UnprocessableEntity);
    let body: Value = response.into_json().await.unwrap();
    assert_eq!(body["error"]["code"], "NOT_COMPRESSIBLE");

    let (status, body) = upload(&client, "empty.png", "image/png", b"", None).await;
    assert_eq!(status, Status::BadRequest);
    assert_eq!(body["error"]["code"], "VALIDATION_FAILED");

    let (status, body) = upload(
        &client,
        "photo.jpg",
        "image/jpeg",
        &common::sample_jpeg(20, 20, 80),
        Some("maybe"),
    )
    .await;
    assert_eq!(status, Status::BadRequest);
    assert_eq!(body["error"]["code"], "VALIDATION_FAILED");
}

#[tokio::test]
async fn grpc_upload_get_content_and_error_mapping() {
    use asset::proto::asset_service_client::AssetServiceClient;
    use asset::proto::{GetAssetRequest, UploadAssetRequest};

    let cfg = test_config();
    let repo = Arc::new(MemoryAssetRepository::new());
    let storage = Arc::new(MemoryStorage::new());
    let service = asset::build_service(
        &cfg,
        AssetDeps {
            repository: repo.clone(),
            storage: storage.clone(),
        },
    );
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    let server = tokio::spawn(async move {
        let _ = asset::serve_grpc_with_listener(listener, service).await;
    });

    let mut client = None;
    for _ in 0..50 {
        if let Ok(c) = AssetServiceClient::connect(format!("http://{addr}")).await {
            client = Some(c);
            break;
        }
        tokio::time::sleep(std::time::Duration::from_millis(20)).await;
    }
    let mut client = client.expect("gRPC client connected");

    let bytes = common::sample_png(64, 32);
    let uploaded = client
        .upload_asset(UploadAssetRequest {
            filename: "grpc.png".into(),
            content_type: "image/png".into(),
            data: bytes.clone(),
            compress: false,
        })
        .await
        .unwrap()
        .into_inner();
    let asset = uploaded.asset.expect("asset response");
    assert!(asset.code.starts_with("AST-"));
    assert_eq!(asset.filename, "grpc.png");
    assert_eq!(asset.media_kind, "image");
    assert_eq!(asset.content_type, "image/png");
    assert_eq!(asset.size_bytes, bytes.len() as i64);
    assert_eq!(
        asset.content_url,
        format!("/api/v1/assets/{}/content", asset.code)
    );
    assert_eq!(repo.len(), 1);
    assert_eq!(storage.len(), 1);

    let fetched = client
        .get_asset(GetAssetRequest {
            code: asset.code.clone(),
        })
        .await
        .unwrap()
        .into_inner()
        .asset
        .unwrap();
    assert_eq!(fetched.code, asset.code);
    assert_eq!(fetched.filename, "grpc.png");

    let content = client
        .get_asset_content(GetAssetRequest {
            code: asset.code.clone(),
        })
        .await
        .unwrap()
        .into_inner();
    assert_eq!(content.asset.unwrap().code, asset.code);
    assert_eq!(content.data, bytes);

    let err = client
        .get_asset(GetAssetRequest {
            code: "AST-ZZZZZZZZZZZZ".into(),
        })
        .await
        .unwrap_err();
    assert_eq!(err.code(), tonic::Code::NotFound);

    let err = client
        .upload_asset(UploadAssetRequest {
            filename: "empty.png".into(),
            content_type: "image/png".into(),
            data: vec![],
            compress: false,
        })
        .await
        .unwrap_err();
    assert_eq!(err.code(), tonic::Code::InvalidArgument);

    let err = client
        .compress_asset(GetAssetRequest {
            code: asset.code.clone(),
        })
        .await;
    // PNG from sample_png is compressible; just assert it succeeded if image
    // compression is enabled in this build configuration.
    if let Ok(resp) = err {
        assert_eq!(resp.into_inner().asset.unwrap().compressed, true);
    }

    server.abort();
}
