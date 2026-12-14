fn main() {
    tauri_build::try_build(
        tauri_build::Attributes::new()
            .app_manifest(tauri_build::AppManifest::new().commands(&["notify", "notify_status", "notify_settings", "set_zoom", "update_reply"])),
    )
    .expect("tauri build");
}
