use asset::build_runtime_from_config;
use asset::config::Config;
use asset::serve_grpc;

#[tokio::main]
async fn main() -> anyhow::Result<()> {
    tracing_subscriber::fmt()
        .with_env_filter(
            tracing_subscriber::EnvFilter::try_from_default_env()
                .unwrap_or_else(|_| tracing_subscriber::EnvFilter::new("info")),
        )
        .init();

    let config_path = std::env::var("ASSET_CONFIG_PATH").unwrap_or_else(|_| {
        if std::path::Path::new("configs/config.yaml").exists() {
            "configs/config.yaml".to_string()
        } else {
            String::new()
        }
    });
    let cfg = Config::load(&config_path)?;
    tracing::info!(
        http_addr = %cfg.server.http_addr,
        grpc_addr = %cfg.server.grpc_addr,
        storage_provider = %cfg.storage.provider,
        bucket = %cfg.storage.bucket,
        "starting EduLink asset service"
    );

    let runtime = build_runtime_from_config(&cfg).await?;
    let grpc_cfg = cfg.clone();
    let grpc_service = runtime.service;
    tokio::spawn(async move {
        if let Err(err) = serve_grpc(&grpc_cfg, grpc_service).await {
            tracing::error!(error = %err, "asset gRPC server stopped");
        }
    });

    let _ = runtime.rocket.launch().await?;
    Ok(())
}
