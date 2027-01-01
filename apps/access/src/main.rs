use access::build_from_config;
use access::config::Config;

#[tokio::main]
async fn main() -> anyhow::Result<()> {
    tracing_subscriber::fmt()
        .with_env_filter(
            tracing_subscriber::EnvFilter::try_from_default_env()
                .unwrap_or_else(|_| tracing_subscriber::EnvFilter::new("info")),
        )
        .init();

    let config_path = std::env::var("ACCESS_CONFIG_PATH").unwrap_or_else(|_| {
        if std::path::Path::new("configs/config.yaml").exists() {
            "configs/config.yaml".to_string()
        } else {
            String::new()
        }
    });
    let cfg = Config::load(&config_path)?;
    tracing::info!(
        http_addr = %cfg.server.http_addr,
        "starting EduLink access service"
    );

    let rocket = build_from_config(&cfg).await?;
    let _ = rocket.launch().await?;
    Ok(())
}
