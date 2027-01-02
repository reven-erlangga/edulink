//! gRPC adapter for the asset service using the generated protobuf contract.

use std::sync::Arc;

use tonic::{Request, Response, Status};

use crate::error::AppError;
use crate::features::assets::application::service::{AssetService, UploadAssetInput};
use crate::features::assets::domain::asset::Asset;
use crate::proto::asset_service_server::{AssetService as AssetServiceTrait, AssetServiceServer};
use crate::proto::{
    Asset as ProtoAsset, CompressAssetResponse, GetAssetContentResponse, GetAssetRequest,
    GetAssetResponse, UploadAssetRequest, UploadAssetResponse,
};

#[derive(Clone)]
pub struct AssetGrpcServer {
    service: Arc<AssetService>,
}

impl AssetGrpcServer {
    pub fn new(service: Arc<AssetService>) -> Self {
        Self { service }
    }
}

pub fn grpc_service(service: Arc<AssetService>) -> AssetServiceServer<AssetGrpcServer> {
    AssetServiceServer::new(AssetGrpcServer::new(service))
}

fn to_proto(asset: &Asset) -> ProtoAsset {
    ProtoAsset {
        id: asset.id.to_string(),
        code: asset.code.as_str().to_string(),
        filename: asset.filename.clone(),
        media_kind: asset.media_kind.as_str().to_string(),
        content_type: asset.content_type.clone(),
        original_size_bytes: asset.original_size_bytes,
        size_bytes: asset.size_bytes,
        width: asset.width,
        height: asset.height,
        duration_seconds: asset.duration_seconds,
        compressed: asset.compressed,
        content_url: format!("/api/v1/assets/{}/content", asset.code.as_str()),
        created_at: asset.created_at.to_rfc3339(),
        updated_at: asset.updated_at.to_rfc3339(),
    }
}

fn map_error(err: AppError) -> Status {
    match err {
        AppError::Validation(msg) => Status::invalid_argument(msg),
        AppError::NotFound => Status::not_found("asset not found"),
        AppError::NotCompressible(msg) => Status::failed_precondition(msg),
        AppError::Unavailable(msg) => Status::unavailable(msg),
        AppError::Storage(_)
        | AppError::Database(_)
        | AppError::Compression(_)
        | AppError::Internal(_) => Status::internal("internal asset service error"),
    }
}

#[tonic::async_trait]
impl AssetServiceTrait for AssetGrpcServer {
    async fn upload_asset(
        &self,
        request: Request<UploadAssetRequest>,
    ) -> Result<Response<UploadAssetResponse>, Status> {
        let req = request.into_inner();
        let asset = self
            .service
            .upload(UploadAssetInput {
                filename: req.filename,
                content_type: req.content_type,
                bytes: req.data,
                compress: req.compress,
            })
            .await
            .map_err(map_error)?;
        Ok(Response::new(UploadAssetResponse {
            asset: Some(to_proto(&asset)),
        }))
    }

    async fn get_asset(
        &self,
        request: Request<GetAssetRequest>,
    ) -> Result<Response<GetAssetResponse>, Status> {
        let asset = self
            .service
            .get(&request.into_inner().code)
            .await
            .map_err(map_error)?;
        Ok(Response::new(GetAssetResponse {
            asset: Some(to_proto(&asset)),
        }))
    }

    async fn get_asset_content(
        &self,
        request: Request<GetAssetRequest>,
    ) -> Result<Response<GetAssetContentResponse>, Status> {
        let (asset, bytes) = self
            .service
            .get_content(&request.into_inner().code)
            .await
            .map_err(map_error)?;
        Ok(Response::new(GetAssetContentResponse {
            asset: Some(to_proto(&asset)),
            data: bytes,
        }))
    }

    async fn compress_asset(
        &self,
        request: Request<GetAssetRequest>,
    ) -> Result<Response<CompressAssetResponse>, Status> {
        let asset = self
            .service
            .compress(&request.into_inner().code)
            .await
            .map_err(map_error)?;
        Ok(Response::new(CompressAssetResponse {
            asset: Some(to_proto(&asset)),
        }))
    }
}
