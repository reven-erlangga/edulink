//! EduLink Asset service library: exposes Rocket app wiring and the asset
//! feature domain so integration tests can instantiate the full stack.

pub mod config;
pub mod error;
pub mod features;

use std::sync::Arc;

use rocket::Build;
use rocket::Rocket;

use crate::config::Config;
use crate::features::assets::api::{self, AppState};
use crate::features::assets::application::compressor::{CompressionPolicy, CompressionRegistry};
use crate::features::assets::application::service::AssetService;
use crate::features::assets::domain::repository::AssetRepository;
use crate::features::assets::domain::storage::ObjectStorage;
use crate::features::assets::infrastructure::image_compressor::ImageCompressor;
use crate::features::assets::infrastructure::memory_storage::MemoryStorage;
use crate::features::assets::infrastructure::minio_storage::MinioStorage;
use crate::features::assets::infrastructure::postgres_repository::PostgresAssetRepository;
use crate::features::assets::infrastructure::video_compressor::VideoCompressor;

/// Dependencies injected into the Rocket app (ports allow test doubles).
pub struct AssetDeps {
    pub repository: Arc<dyn AssetRepository>,
    pub storage: Arc<dyn ObjectStorage>,
}

/// Build the Rocket instance from config and already-constructed ports.
pub fn build_rocket(cfg: &Config, deps: AssetDeps) -> anyhow::Result<Rocket<Build>> {
    let policy = CompressionPolicy::from(&cfg.compression);
    let compression = CompressionRegistry::new(vec![
        Box::new(ImageCompressor::new()),
        Box::new(VideoCompressor::new()),
    ]);
    let service = AssetService::new(
        deps.repository,
        deps.storage,
        Arc::new(compression),
        policy,
        cfg.max_upload_bytes(),
    );

    let addr = cfg.socket_addr()?;
    let figment = rocket::Config::figment()
        .merge(("address", addr.ip().to_string()))
        .merge(("port", addr.port()))
        .merge((
            "limits",
            serde_json::json!({ "file": format!("{} MiB", cfg.compression.max_upload_mb) }),
        ));

    let rocket = rocket::custom(figment)
        .manage(AppState {
            service: Arc::new(service),
        })
        .mount(
            "/",
            rocket::routes![
                api::health,
                api::upload_asset,
                api::get_asset,
                api::get_asset_content,
                api::compress_asset,
            ],
        )
        .register(
            "/",
            rocket::catchers![crate::error::not_found, crate::error::payload_too_large],
        );
    Ok(rocket)
}

/// Build production dependencies from config: PostgreSQL repository plus the
/// configured object storage adapter (MinIO/S3 or memory for local dev).
pub async fn build_from_config(cfg: &Config) -> anyhow::Result<Rocket<Build>> {
    let repository = Arc::new(
        PostgresAssetRepository::connect(&cfg.database.url, cfg.database.max_connections).await?,
    );
    let storage: Arc<dyn ObjectStorage> = match cfg.storage.provider.as_str() {
        "minio" | "s3" => Arc::new(MinioStorage::from_config(&cfg.storage)?),
        "memory" => Arc::new(MemoryStorage::new()),
        other => anyhow::bail!("unsupported storage provider {other}"),
    };
    build_rocket(
        cfg,
        AssetDeps {
            repository,
            storage,
        },
    )
}
