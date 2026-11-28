fn main() {
    println!("cargo:rerun-if-env-changed=BINERP_BASE_URL");
    if let Ok(value) = std::env::var("BINERP_BASE_URL") {
        println!("cargo:rustc-env=BINERP_BASE_URL={value}");
    }
    tauri_build::build();
}
