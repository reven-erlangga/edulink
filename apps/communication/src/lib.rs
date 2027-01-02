//! EduLink Communication service library: exposes the Rocket app wiring and
//! the chat feature so integration tests can instantiate the full stack.

pub mod auth;
pub mod config;
pub mod error;
pub mod features;
pub mod integration;
pub mod proto;

#[cfg(test)]
pub mod test_support;

use std::sync::Arc;

use rocket::Build;
use rocket::Rocket;

use crate::auth::TokenVerifier;
use crate::config::Config;
use crate::features::chat::api::{self, AppState};
use crate::features::chat::application::service::ChatService;
use crate::features::chat::domain::repository::ChatRepository;
use crate::features::chat::infrastructure::mongo_repository::MongoChatRepository;
use crate::features::search::{DisabledSearchGateway, MeiliSearchGateway, SearchGateway};
use crate::integration::asset::{AssetGateway, GrpcAssetGateway, UnavailableAssetGateway};

/// Dependencies injected into the Rocket app (the repository port allows test
/// doubles and MongoDB in production/E2E).
pub struct ChatDeps {
    pub repository: Arc<dyn ChatRepository>,
    pub asset: Arc<dyn AssetGateway>,
    pub search: Arc<dyn SearchGateway>,
}

/// Build the Rocket instance from config and an already-constructed repository.
pub fn build_rocket(cfg: &Config, deps: ChatDeps) -> anyhow::Result<Rocket<Build>> {
    let verifier = TokenVerifier::new(&cfg.auth)?;
    let service = ChatService::new(
        deps.repository,
        deps.asset,
        deps.search,
        &cfg.chat,
        &cfg.search,
    );
    let addr = cfg.socket_addr()?;
    let figment = rocket::Config::figment()
        .merge(("address", addr.ip().to_string()))
        .merge(("port", addr.port()));

    let rocket = rocket::custom(figment)
        .manage(Arc::new(verifier))
        .manage(AppState {
            service: Arc::new(service),
        })
        .mount(
            "/",
            rocket::routes![
                api::health,
                api::me,
                api::create_direct_room,
                api::create_group_room,
                api::list_rooms,
                api::get_room,
                api::add_members,
                api::remove_member,
                api::list_messages,
                api::upload_attachment,
                api::send_message,
                api::mark_read,
                api::delete_message,
                api::search,
            ],
        )
        .register(
            "/",
            rocket::catchers![
                crate::error::bad_request,
                crate::error::not_found,
                crate::error::payload_too_large,
                crate::error::unprocessable,
                crate::error::internal,
            ],
        );
    Ok(rocket)
}

/// Production wiring: connect the MongoDB repository and build Rocket.
pub async fn build_from_config(cfg: &Config) -> anyhow::Result<Rocket<Build>> {
    let repository: Arc<dyn ChatRepository> = Arc::new(
        MongoChatRepository::connect(&cfg.mongo.uri, &cfg.mongo.db, cfg.mongo.max_pool_size)
            .await?,
    );
    let search: Arc<dyn SearchGateway> = if cfg.search.meili_url.trim().is_empty() {
        Arc::new(DisabledSearchGateway)
    } else {
        let gateway = MeiliSearchGateway::new(&cfg.search);
        if let Err(err) = gateway.ping().await {
            tracing::warn!(error = %err, "meilisearch not reachable at startup; indexing will retry");
        }
        Arc::new(gateway)
    };
    let asset: Arc<dyn AssetGateway> = if cfg.asset.grpc_url.trim().is_empty() {
        Arc::new(UnavailableAssetGateway::new(
            "asset.grpc_url belum dikonfigurasi",
        ))
    } else {
        Arc::new(GrpcAssetGateway::connect(&cfg.asset)?)
    };
    build_rocket(
        cfg,
        ChatDeps {
            repository,
            asset,
            search,
        },
    )
}
