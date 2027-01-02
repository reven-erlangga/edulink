fn main() -> Result<(), Box<dyn std::error::Error>> {
    let protoc = protoc_bin_vendored::protoc_bin_path()?;
    std::env::set_var("PROTOC", protoc);
    tonic_prost_build::configure()
        .build_server(true)
        .build_client(true)
        .compile_protos(&["api/proto/asset/v1/asset.proto"], &["api/proto"])?;
    println!("cargo:rerun-if-changed=api/proto/asset/v1/asset.proto");
    Ok(())
}
