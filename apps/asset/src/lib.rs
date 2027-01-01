//! EduLink Asset service library: exposes Rocket and gRPC app wiring and the
//! asset feature domain so integration tests can instantiate the full stack.

pub mod config;
pub mod error;
pub mod features;
pub mod proto;

use std::sync::Arc;

use rocket::Build;
use rocket::Rocket;
use tokio::net::TcpListener;
use tokio_stream::wrappers::TcpListenerStream;

use crate::config::Config;
use crate::features::assets::api::{self, AppState};
use crate::features::assets::application::compressor::{CompressionPolicy, CompressionRegistry};
use crate::features::assets::application::service::AssetService;
use crate::features::assets::domain::repository::AssetRepository;
use crate::features::assets::domain::storage::ObjectStorage;
use crate::features::assets::grpc::{grpc_service, AssetGrpcServer};
use crate::features::assets::infrastructure::image_compressor::ImageCompressor;
use crate::features::assets::infrastructure::memory_storage::MemoryStorage;
use crate::features::assets::infrastructure::minio_storage::MinioStorage;
use crate::features::assets::infrastructure::postgres_repository::PostgresAssetRepository;
use crate::features::assets::infrastructure::video_compressor::VideoCompressor;

/// Dependencies injected into the asset app (ports allow test doubles).
pub struct AssetDeps {
    pub repository: Arc<dyn AssetRepository>,
    pub storage: Arc<dyn ObjectStorage>,
}

/// Build the asset application service from config and ports.
pub fn build_service(cfg: &Config, deps: AssetDeps) -> Arc<AssetService> {
    let policy = CompressionPolicy::from(&cfg.compression);
    let compression = CompressionRegistry::new(vec![
        Box::new(ImageCompressor::new()),
        Box::new(VideoCompressor::new()),
    ]);
    Arc::new(AssetService::new(
        deps.repository,
        deps.storage,
        Arc::new(compression),
        policy,
        cfg.max_upload_bytes(),
    ))
}

/// Build the Rocket HTTP instance for an already-constructed service.
pub fn build_rocket_with_service(
    cfg: &Config,
    service: Arc<AssetService>,
) -> anyhow::Result<Rocket<Build>> {
    let addr = cfg.socket_addr()?;
    let figment = rocket::Config::figment()
        .merge(("address", addr.ip().to_string()))
        .merge(("port", addr.port()))
        .merge((
            "limits",
            serde_json::json!({ "file": format!("{} MiB", cfg.compression.max_upload_mb) }),
        ));

    let rocket = rocket::custom(figment)
        .manage(AppState { service })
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

/// Build the Rocket instance from config and already-constructed ports.
pub fn build_rocket(cfg: &Config, deps: AssetDeps) -> anyhow::Result<Rocket<Build>> {
    let service = build_service(cfg, deps);
    build_rocket_with_service(cfg, service)
}

/// Rocket instance plus the shared service handle used to start gRPC.
pub struct AssetRuntime {
    pub rocket: Rocket<Build>,
    pub service: Arc<AssetService>,
}

/// Production wiring: connect PostgreSQL and storage, then build both the
/// shared asset service and the Rocket HTTP instance.
pub async fn build_runtime_from_config(cfg: &Config) -> anyhow::Result<AssetRuntime> {
    let repository = Arc::new(
        PostgresAssetRepository::connect(&cfg.database.url, cfg.database.max_connections).await?,
    );
    let storage: Arc<dyn ObjectStorage> = match cfg.storage.provider.as_str() {
        "minio" | "s3" => Arc::new(MinioStorage::from_config(&cfg.storage)?),
        "memory" => Arc::new(MemoryStorage::new()),
        other => anyhow::bail!("unsupported storage provider {other}"),
    };
    let service = build_service(
        cfg,
        AssetDeps {
            repository,
            storage,
        },
    );
    let rocket = build_rocket_with_service(cfg, service.clone())?;
    Ok(AssetRuntime { rocket, service })
}

/// Build production Rocket instance (HTTP only; used by tests that do not
/// launch the gRPC transport).
pub async fn build_from_config(cfg: &Config) -> anyhow::Result<Rocket<Build>> {
    Ok(build_runtime_from_config(cfg).await?.rocket)
}

/// Build the generated gRPC service server for the asset service.
pub fn build_grpc_service(service: Arc<AssetService>) -> tonic::transport::server::Router {
    tonic::transport::Server::builder().add_service(grpc_service(service))
}

/// Serve the asset gRPC contract on the configured address.
pub async fn serve_grpc(cfg: &Config, service: Arc<AssetService>) -> anyhow::Result<()> {
    let addr = cfg.grpc_socket_addr()?;
    tracing::info!(grpc_addr = %addr, "starting asset gRPC server");
    build_grpc_service(service).serve(addr).await?;
    Ok(())
}

/// Serve the asset gRPC contract on an existing listener (used by tests with
/// an ephemeral port).
pub async fn serve_grpc_with_listener(
    listener: TcpListener,
    service: Arc<AssetService>,
) -> anyhow::Result<()> {
    build_grpc_service(service)
        .serve_with_incoming(TcpListenerStream::new(listener))
        .await?;
    Ok(())
}

/// Handy type alias for tests/clients that need the concrete gRPC server.
pub fn asset_grpc_server(service: Arc<AssetService>) -> AssetGrpcServer {
    AssetGrpcServer::new(service)
}
