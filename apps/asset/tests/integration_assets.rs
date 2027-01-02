//! End-to-end test against real PostgreSQL and MinIO (plus ffmpeg for video).
//!
//! Run with:
//!   ASSET_E2E=1 cargo test --test e2e_assets -- --nocapture
//!
//! Environment overrides:
//!   ASSET_E2E_DATABASE_URL (default postgres://postgres:postgres@127.0.0.1:5432/edulink_asset)
//!   ASSET_E2E_S3_ENDPOINT  (default http://127.0.0.1:19500)
//!   ASSET_E2E_S3_BUCKET    (default edulink-asset-e2e)
//!   ASSET_E2E_S3_ACCESS_KEY / ASSET_E2E_S3_SECRET_KEY (default minioadmin)
//!
//! Without `ASSET_E2E=1` the test skips, so `cargo test` stays hermetic.

mod common;

use std::net::TcpListener;
use std::time::Duration;

use asset::build_runtime_from_config;
use asset::config::Config;
use asset::features::assets::domain::storage::ObjectStorage;
use asset::features::assets::infrastructure::minio_storage::MinioStorage;
use reqwest::multipart;
use serde_json::Value;

fn env_or(key: &str, default: &str) -> String {
    std::env::var(key).unwrap_or_else(|_| default.to_string())
}

fn free_port() -> u16 {
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    listener.local_addr().unwrap().port()
}

fn integration_config() -> Config {
    let mut cfg = Config::default();
    cfg.server.http_addr = format!("127.0.0.1:{}", free_port());
    cfg.database.url = env_or(
        "ASSET_E2E_DATABASE_URL",
        "postgres://postgres:postgres@127.0.0.1:5432/edulink_asset",
    );
    cfg.database.max_connections = 5;
    cfg.storage.provider = "minio".into();
    cfg.storage.endpoint = env_or("ASSET_E2E_S3_ENDPOINT", "http://127.0.0.1:19500");
    cfg.storage.region = env_or("ASSET_E2E_S3_REGION", "us-east-1");
    cfg.storage.bucket = env_or("ASSET_E2E_S3_BUCKET", "edulink-asset-e2e");
    cfg.storage.access_key = env_or("ASSET_E2E_S3_ACCESS_KEY", "minioadmin");
    cfg.storage.secret_key = env_or("ASSET_E2E_S3_SECRET_KEY", "minioadmin");
    cfg.storage.path_style = true;
    cfg.compression.image_quality = 40;
    cfg.compression.image_max_dimension = 200;
    cfg.compression.video_max_height = 120;
    cfg.compression.video_preset = "ultrafast".into();
    cfg.compression.video_crf = 30;
    cfg.compression.video_audio_bitrate = "64k".into();
    cfg
}

async fn wait_ready(client: &reqwest::Client, base: &str) {
    for _ in 0..80 {
        if let Ok(resp) = client.get(format!("{base}/healthz")).send().await {
            if resp.status().is_success() {
                return;
            }
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    panic!("asset service did not become ready at {base}");
}

#[tokio::test]
async fn integration_upload_lookup_compress_through_postgres_and_minio() {
    if std::env::var("ASSET_E2E").as_deref() != Ok("1") {
        eprintln!("skipping e2e test: set ASSET_E2E=1 with PostgreSQL and MinIO running");
        return;
    }

    let cfg = integration_config();
    let base = format!("http://{}", cfg.server.http_addr);
    let runtime = build_runtime_from_config(&cfg)
        .await
        .expect("build service against real PostgreSQL");
    let grpc_listener = tokio::net::TcpListener::bind("127.0.0.1:0")
        .await
        .expect("bind ephemeral gRPC port");
    let grpc_addr = grpc_listener.local_addr().unwrap();
    let grpc_service = runtime.service;
    let grpc_server = tokio::spawn(async move {
        let _ = asset::serve_grpc_with_listener(grpc_listener, grpc_service).await;
    });
    let server = tokio::spawn(async move {
        let _ = runtime.rocket.launch().await;
    });

    let http = reqwest::Client::builder()
        .timeout(Duration::from_secs(30))
        .build()
        .unwrap();
    wait_ready(&http, &base).await;

    let s3 = MinioStorage::from_config(&cfg.storage).unwrap();
    s3.health().await.expect("minio bucket must be reachable");
    let pool = sqlx::postgres::PgPoolOptions::new()
        .max_connections(2)
        .connect(&cfg.database.url)
        .await
        .expect("connect postgres for assertions");

    let mut created_codes: Vec<String> = Vec::new();

    // 1. Upload an image and fetch metadata + content by unique code.
    let original = common::sample_jpeg(800, 600, 95);
    let form = multipart::Form::new().part(
        "file",
        multipart::Part::bytes(original.clone())
            .file_name("e2e-photo.jpg")
            .mime_str("image/jpeg")
            .unwrap(),
    );
    let resp = http
        .post(format!("{base}/api/v1/assets"))
        .multipart(form)
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), reqwest::StatusCode::CREATED);
    let created: Value = resp.json().await.unwrap();
    let code = created["code"].as_str().unwrap().to_string();
    assert!(code.starts_with("AST-"));
    assert_eq!(created["size_bytes"], original.len() as i64);
    created_codes.push(code.clone());

    let resp = http
        .get(format!("{base}/api/v1/assets/{code}"))
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), reqwest::StatusCode::OK);
    let meta: Value = resp.json().await.unwrap();
    assert_eq!(meta["filename"], "e2e-photo.jpg");
    assert_eq!(meta["media_kind"], "image");

    let resp = http
        .get(format!("{base}/api/v1/assets/{code}/content"))
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), reqwest::StatusCode::OK);
    assert_eq!(
        resp.headers()
            .get("content-type")
            .and_then(|v| v.to_str().ok()),
        Some("image/jpeg")
    );
    let fetched = resp.bytes().await.unwrap().to_vec();
    assert_eq!(fetched, original);

    // 2. Compress the image through the API and verify storage + DB + content.
    let resp = http
        .post(format!("{base}/api/v1/assets/{code}/compress"))
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), reqwest::StatusCode::OK);
    let compressed: Value = resp.json().await.unwrap();
    assert_eq!(compressed["compressed"], true);
    assert_eq!(compressed["width"], 200);
    assert_eq!(compressed["height"], 150);
    assert!(
        compressed["size_bytes"].as_i64().unwrap() < original.len() as i64,
        "compressed image should be smaller"
    );

    let resp = http
        .get(format!("{base}/api/v1/assets/{code}/content"))
        .send()
        .await
        .unwrap();
    let after = resp.bytes().await.unwrap().to_vec();
    let decoded = image::load_from_memory(&after).unwrap();
    assert_eq!((decoded.width(), decoded.height()), (200, 150));

    // MinIO object was overwritten with the compressed bytes.
    let stored_object = s3.get(&format!("assets/{code}")).await.unwrap();
    assert_eq!(stored_object, after);

    // PostgreSQL row reflects the compressed metadata.
    let row =
        sqlx::query("SELECT size_bytes, compressed, width, height FROM assets WHERE code = $1")
            .bind(&code)
            .fetch_one(&pool)
            .await
            .expect("asset row exists");
    use sqlx::Row;
    let db_size: i64 = row.get("size_bytes");
    let db_compressed: bool = row.get("compressed");
    let db_width: Option<i32> = row.get("width");
    assert_eq!(db_size, after.len() as i64);
    assert!(db_compressed);
    assert_eq!(db_width, Some(200));

    // 3. Upload with inline compression flag.
    let inline = common::sample_png(500, 250);
    let form = multipart::Form::new().text("compress", "true").part(
        "file",
        multipart::Part::bytes(inline)
            .file_name("inline.png")
            .mime_str("image/png")
            .unwrap(),
    );
    let resp = http
        .post(format!("{base}/api/v1/assets"))
        .multipart(form)
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), reqwest::StatusCode::CREATED);
    let inline_meta: Value = resp.json().await.unwrap();
    assert_eq!(inline_meta["compressed"], true);
    assert_eq!(inline_meta["width"], 200);
    created_codes.push(inline_meta["code"].as_str().unwrap().to_string());

    // 4. Video compression (needs ffmpeg on the machine).
    if let Some(video) = common::sample_mp4(640, 480, 1) {
        let form = multipart::Form::new().part(
            "file",
            multipart::Part::bytes(video)
                .file_name("e2e-clip.mp4")
                .mime_str("video/mp4")
                .unwrap(),
        );
        let resp = http
            .post(format!("{base}/api/v1/assets"))
            .multipart(form)
            .send()
            .await
            .unwrap();
        assert_eq!(resp.status(), reqwest::StatusCode::CREATED);
        let video_meta: Value = resp.json().await.unwrap();
        let video_code = video_meta["code"].as_str().unwrap().to_string();
        created_codes.push(video_code.clone());

        let resp = http
            .post(format!("{base}/api/v1/assets/{video_code}/compress"))
            .send()
            .await
            .unwrap();
        assert_eq!(resp.status(), reqwest::StatusCode::OK);
        let compressed_video: Value = resp.json().await.unwrap();
        assert_eq!(compressed_video["compressed"], true);
        assert_eq!(compressed_video["content_type"], "video/mp4");
        assert_eq!(compressed_video["height"], 120);
        assert_eq!(compressed_video["width"], 160);
    } else {
        eprintln!("ffmpeg not available: skipped video part of e2e test");
    }

    // 5. Unknown code returns a JSON 404.
    let resp = http
        .get(format!("{base}/api/v1/assets/AST-ZZZZZZZZZZZZ"))
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), reqwest::StatusCode::NOT_FOUND);
    let body: Value = resp.json().await.unwrap();
    assert_eq!(body["error"]["code"], "ASSET_NOT_FOUND");

    // 6. gRPC/protobuf contract against the same real PostgreSQL + MinIO.
    use asset::proto::asset_service_client::AssetServiceClient;
    use asset::proto::{GetAssetRequest, UploadAssetRequest};

    let mut grpc_client = None;
    for _ in 0..50 {
        if let Ok(client) = AssetServiceClient::connect(format!("http://{grpc_addr}")).await {
            grpc_client = Some(client);
            break;
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    let mut grpc_client = grpc_client.expect("asset gRPC server reachable");

    let grpc_png = common::sample_png(120, 80);
    let grpc_uploaded = grpc_client
        .upload_asset(UploadAssetRequest {
            filename: "grpc-e2e.png".into(),
            content_type: "image/png".into(),
            data: grpc_png.clone(),
            compress: false,
        })
        .await
        .expect("gRPC UploadAsset")
        .into_inner()
        .asset
        .expect("asset in gRPC response");
    let grpc_code = grpc_uploaded.code.clone();
    assert!(grpc_code.starts_with("AST-"));
    assert_eq!(grpc_uploaded.filename, "grpc-e2e.png");
    assert_eq!(grpc_uploaded.size_bytes, grpc_png.len() as i64);
    assert_eq!(
        grpc_uploaded.content_url,
        format!("/api/v1/assets/{grpc_code}/content")
    );
    created_codes.push(grpc_code.clone());

    let grpc_meta = grpc_client
        .get_asset(GetAssetRequest {
            code: grpc_code.clone(),
        })
        .await
        .expect("gRPC GetAsset")
        .into_inner()
        .asset
        .expect("asset in gRPC get response");
    assert_eq!(grpc_meta.filename, "grpc-e2e.png");

    let grpc_content = grpc_client
        .get_asset_content(GetAssetRequest {
            code: grpc_code.clone(),
        })
        .await
        .expect("gRPC GetAssetContent")
        .into_inner();
    assert_eq!(grpc_content.data, grpc_png);
    assert_eq!(
        s3.get(&format!("assets/{grpc_code}")).await.unwrap(),
        grpc_png
    );

    // gRPC errors map to stable status codes.
    let grpc_err = grpc_client
        .get_asset(GetAssetRequest {
            code: "AST-ZZZZZZZZZZZZ".into(),
        })
        .await
        .unwrap_err();
    assert_eq!(grpc_err.code(), tonic::Code::NotFound);

    // Cleanup test data from PostgreSQL and MinIO.
    for code in &created_codes {
        let _ = s3.delete(&format!("assets/{code}")).await;
        let _ = sqlx::query("DELETE FROM assets WHERE code = $1")
            .bind(code)
            .execute(&pool)
            .await;
    }
    server.abort();
    grpc_server.abort();
}
