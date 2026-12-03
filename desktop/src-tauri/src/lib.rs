use std::io::{Read, Write};
use std::net::{TcpListener, TcpStream};
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::sync::Mutex;
use std::time::{Duration, Instant};

use tauri::menu::{Menu, MenuItem, PredefinedMenuItem, Submenu};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::webview::{DownloadEvent, NewWindowResponse};
use tauri::{AppHandle, Manager, RunEvent, Url, WebviewUrl, WebviewWindow, WebviewWindowBuilder, WindowEvent};

const MAIN: &str = "main";
const EXIT_ALREADY_RUNNING: i32 = 3;

#[derive(Default)]
struct Server {
    child: Mutex<Option<Child>>,
    origin: Mutex<Option<Url>>,
}

fn data_dir() -> PathBuf {
    if let Some(d) = std::env::var_os("KHINETIC_DATA").filter(|d| !d.is_empty()) {
        return PathBuf::from(d);
    }
    let home = std::env::var_os("HOME").map(PathBuf::from).unwrap_or_else(|| PathBuf::from("/tmp"));
    home.join(".khinetic")
}

fn port_of(url: &str) -> Option<u16> {
    let u = Url::parse(url.trim()).ok()?;
    u.port_or_known_default()
}

fn alive(port: u16) -> bool {
    let Ok(mut s) = TcpStream::connect_timeout(&([127, 0, 0, 1], port).into(), Duration::from_millis(400)) else {
        return false;
    };
    let _ = s.set_read_timeout(Some(Duration::from_secs(2)));
    let req = format!("GET /api/meta HTTP/1.0\r\nHost: localhost:{port}\r\n\r\n");
    if s.write_all(req.as_bytes()).is_err() {
        return false;
    }
    let mut buf = [0u8; 12];
    s.read_exact(&mut buf).is_ok() && buf.starts_with(b"HTTP/1.") && &buf[9..12] == b"200"
}

fn running_port(dir: &Path) -> Option<u16> {
    let url = std::fs::read_to_string(dir.join("url")).ok()?;
    let port = port_of(&url)?;
    alive(port).then_some(port)
}

fn free_port() -> u16 {
    TcpListener::bind("127.0.0.1:0").and_then(|l| l.local_addr()).map(|a| a.port()).unwrap_or(7790)
}

fn login_path() -> Option<String> {
    let shell = std::env::var("SHELL").unwrap_or_else(|_| "/bin/zsh".into());
    let mut child = Command::new(shell)
        .args(["-l", "-c", "printf %s \"$PATH\""])
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    let end = Instant::now() + Duration::from_secs(4);
    loop {
        match child.try_wait() {
            Ok(Some(_)) => break,
            Ok(None) if Instant::now() < end => std::thread::sleep(Duration::from_millis(50)),
            _ => {
                let _ = child.kill();
                return None;
            }
        }
    }
    let mut out = String::new();
    child.stdout.take()?.read_to_string(&mut out).ok()?;
    let out = out.trim().to_string();
    (!out.is_empty()).then_some(out)
}

fn sidecar() -> Option<PathBuf> {
    let exe = std::env::current_exe().ok()?;
    let p = exe.parent()?.join("khinetic");
    p.exists().then_some(p)
}

enum Start {
    Running(u16),
    Spawned(u16, Child),
}

fn start_server(dir: &Path) -> Result<Start, String> {
    if let Some(p) = running_port(dir) {
        return Ok(Start::Running(p));
    }
    let bin = sidecar().ok_or("The Khinetic server is missing from the app bundle.")?;
    std::fs::create_dir_all(dir).map_err(|e| e.to_string())?;
    let port = free_port();
    let log = std::fs::OpenOptions::new()
        .create(true)
        .append(true)
        .open(dir.join("desktop.log"))
        .map_err(|e| e.to_string())?;
    let mut cmd = Command::new(bin);
    cmd.args(["-addr", &format!("127.0.0.1:{port}"), "-data"])
        .arg(dir)
        .args(["-host", "localhost", "-parent", &std::process::id().to_string()])
        .stdin(Stdio::null())
        .stdout(log.try_clone().map_err(|e| e.to_string())?)
        .stderr(log);
    if let Some(path) = login_path() {
        cmd.env("PATH", path);
    }
    let mut child = cmd.spawn().map_err(|e| format!("Couldn't start the server: {e}"))?;
    let end = Instant::now() + Duration::from_secs(20);
    while Instant::now() < end {
        if let Ok(Some(st)) = child.try_wait() {
            if st.code() == Some(EXIT_ALREADY_RUNNING) {
                std::thread::sleep(Duration::from_millis(500));
                return running_port(dir).map(Start::Running).ok_or_else(|| "Another Khinetic is starting. Try again in a moment.".into());
            }
            return Err(format!("The server stopped ({st}). See {}", dir.join("desktop.log").display()));
        }
        if alive(port) {
            return Ok(Start::Spawned(port, child));
        }
        std::thread::sleep(Duration::from_millis(150));
    }
    let _ = child.kill();
    Err("The server took too long to start.".into())
}

fn stop_server(app: &AppHandle) {
    let Some(mut child) = app.state::<Server>().child.lock().unwrap().take() else {
        return;
    };
    let _ = Command::new("kill").args(["-TERM", &child.id().to_string()]).status();
    let end = Instant::now() + Duration::from_secs(12);
    while Instant::now() < end {
        if matches!(child.try_wait(), Ok(Some(_))) {
            return;
        }
        std::thread::sleep(Duration::from_millis(100));
    }
    let _ = child.kill();
}

fn same_origin(a: &Url, b: &Url) -> bool {
    a.scheme() == b.scheme() && a.port_or_known_default() == b.port_or_known_default() && is_local(a) && is_local(b)
}

fn is_local(u: &Url) -> bool {
    matches!(u.host_str(), Some(h) if h == "localhost" || h == "127.0.0.1" || h.ends_with(".localhost"))
}

fn open_external(u: &Url) {
    if matches!(u.scheme(), "http" | "https" | "mailto") {
        let _ = Command::new("open").arg(u.as_str()).spawn();
    }
}

fn unique_download(name: &str) -> PathBuf {
    let dir = std::env::var_os("HOME").map(PathBuf::from).unwrap_or_default().join("Downloads");
    let name = if name.is_empty() { "download" } else { name };
    let first = dir.join(name);
    if !first.exists() {
        return first;
    }
    let (stem, ext) = match name.rsplit_once('.') {
        Some((s, e)) if !s.is_empty() => (s.to_string(), format!(".{e}")),
        _ => (name.to_string(), String::new()),
    };
    (2..1000).map(|i| dir.join(format!("{stem} {i}{ext}"))).find(|p| !p.exists()).unwrap_or(first)
}

const INIT: &str = r##"
(() => {
  document.documentElement.classList.add("native-mac");
  const ipc = window.__TAURI_INTERNALS__;
  if (!ipc || location.protocol !== "http:") return;
  class NativeNotification {
    static permission = "granted";
    static requestPermission() { return Promise.resolve("granted"); }
    constructor(title, opts = {}) { ipc.invoke("notify", { title: String(title), body: String(opts.body || "") }).catch(() => {}); }
    close() {}
  }
  window.Notification = NativeNotification;
  window.addEventListener("DOMContentLoaded", () => {
    const css = document.createElement("style");
    css.textContent = "#side { padding-top: 46px !important; } #notifyBtn { display: none !important; }";
    document.head.append(css);
    const d = document.createElement("div");
    d.setAttribute("data-tauri-drag-region", "");
    d.style.cssText = "position:fixed;top:0;left:0;right:0;height:24px;z-index:40";
    document.body.append(d);
  });
})();
"##;

fn build_window(app: &AppHandle) -> tauri::Result<WebviewWindow> {
    let handle = app.clone();
    let nav_handle = app.clone();
    WebviewWindowBuilder::new(app, MAIN, WebviewUrl::App("index.html".into()))
        .title("Khinetic")
        .inner_size(1320.0, 860.0)
        .min_inner_size(760.0, 520.0)
        .title_bar_style(tauri::TitleBarStyle::Overlay)
        .hidden_title(true)
        .traffic_light_position(tauri::LogicalPosition::new(18.0, 22.0))
        .initialization_script(INIT)
        .on_navigation(move |u| {
            if u.scheme() == "tauri" || u.scheme() == "about" || u.scheme() == "data" || u.scheme() == "blob" {
                return true;
            }
            let origin = nav_handle.state::<Server>().origin.lock().unwrap().clone();
            match origin {
                Some(o) if same_origin(&o, u) => true,
                None if is_local(u) => true,
                _ => {
                    open_external(u);
                    false
                }
            }
        })
        .on_new_window(move |u, _| {
            let origin = handle.state::<Server>().origin.lock().unwrap().clone();
            match origin {
                Some(o) if same_origin(&o, &u) => {
                    if let Some(w) = handle.get_webview_window(MAIN) {
                        let _ = w.navigate(u);
                    }
                }
                _ => open_external(&u),
            }
            NewWindowResponse::Deny
        })
        .on_download(|_, ev| {
            if let DownloadEvent::Requested { url, destination } = ev {
                let name = destination
                    .file_name()
                    .map(|n| n.to_string_lossy().into_owned())
                    .filter(|n| !n.is_empty())
                    .or_else(|| url.path_segments().and_then(|mut s| s.next_back().map(str::to_string)))
                    .unwrap_or_default();
                *destination = unique_download(&name);
            }
            true
        })
        .build()
}

#[tauri::command]
fn notify(title: String, body: String) {
    let q = |t: &str| format!("\"{}\"", t.replace('\\', "\\\\").replace('"', "\\\"").replace(['\n', '\r'], " "));
    let script = format!("display notification {} with title {}", q(&body), q(&title));
    let _ = Command::new("osascript").args(["-e", &script]).spawn();
}

fn show(app: &AppHandle) {
    if let Some(w) = app.get_webview_window(MAIN) {
        let _ = w.unminimize();
        let _ = w.show();
        let _ = w.set_focus();
    }
}

fn go(app: &AppHandle, hash: &str) {
    show(app);
    if let Some(w) = app.get_webview_window(MAIN) {
        let _ = w.eval(format!("location.hash = {hash:?}"));
    }
}

fn report(app: &AppHandle, msg: &str) {
    if let Some(w) = app.get_webview_window(MAIN) {
        let _ = w.eval(format!("window.khineticFailed && window.khineticFailed({msg:?})"));
    }
}

fn boot(app: AppHandle) {
    std::thread::spawn(move || match start_server(&data_dir()) {
        Ok(start) => {
            let port = match start {
                Start::Running(p) => p,
                Start::Spawned(p, child) => {
                    *app.state::<Server>().child.lock().unwrap() = Some(child);
                    p
                }
            };
            let url = Url::parse(&format!("http://localhost:{port}/")).expect("url");
            *app.state::<Server>().origin.lock().unwrap() = Some(url.clone());
            if let Some(w) = app.get_webview_window(MAIN) {
                let _ = w.navigate(url);
            }
        }
        Err(e) => report(&app, &e),
    });
}

fn menu(app: &AppHandle) -> tauri::Result<Menu<tauri::Wry>> {
    let settings = MenuItem::with_id(app, "settings", "Settings…", true, Some("CmdOrCtrl+,"))?;
    let home = MenuItem::with_id(app, "home", "Home", true, Some("CmdOrCtrl+Shift+H"))?;
    let summary = MenuItem::with_id(app, "summary", "Summary", true, Some("CmdOrCtrl+Shift+S"))?;
    let metrics = MenuItem::with_id(app, "metrics", "Metrics", true, Some("CmdOrCtrl+Shift+M"))?;
    let search = MenuItem::with_id(app, "search", "Search…", true, Some("CmdOrCtrl+K"))?;
    let reload = MenuItem::with_id(app, "reload", "Reload", true, Some("CmdOrCtrl+R"))?;
    let data = MenuItem::with_id(app, "data", "Show Data Folder", true, None::<&str>)?;
    let app_menu = Submenu::with_items(
        app,
        "Khinetic",
        true,
        &[
            &PredefinedMenuItem::about(app, Some("About Khinetic"), None)?,
            &PredefinedMenuItem::separator(app)?,
            &settings,
            &PredefinedMenuItem::separator(app)?,
            &PredefinedMenuItem::hide(app, None)?,
            &PredefinedMenuItem::hide_others(app, None)?,
            &PredefinedMenuItem::show_all(app, None)?,
            &PredefinedMenuItem::separator(app)?,
            &PredefinedMenuItem::quit(app, None)?,
        ],
    )?;
    let edit = Submenu::with_items(
        app,
        "Edit",
        true,
        &[
            &PredefinedMenuItem::undo(app, None)?,
            &PredefinedMenuItem::redo(app, None)?,
            &PredefinedMenuItem::separator(app)?,
            &PredefinedMenuItem::cut(app, None)?,
            &PredefinedMenuItem::copy(app, None)?,
            &PredefinedMenuItem::paste(app, None)?,
            &PredefinedMenuItem::select_all(app, None)?,
        ],
    )?;
    let view = Submenu::with_items(
        app,
        "View",
        true,
        &[&home, &summary, &metrics, &search, &PredefinedMenuItem::separator(app)?, &reload, &PredefinedMenuItem::separator(app)?, &PredefinedMenuItem::fullscreen(app, None)?],
    )?;
    let window = Submenu::with_items(
        app,
        "Window",
        true,
        &[&PredefinedMenuItem::minimize(app, None)?, &PredefinedMenuItem::maximize(app, None)?, &PredefinedMenuItem::separator(app)?, &PredefinedMenuItem::close_window(app, None)?],
    )?;
    let help = Submenu::with_items(app, "Help", true, &[&data])?;
    Menu::with_items(app, &[&app_menu, &edit, &view, &window, &help])
}

fn on_menu(app: &AppHandle, id: &str) {
    match id {
        "settings" => go(app, "#/settings"),
        "home" => go(app, "#/floor"),
        "summary" => go(app, "#/summary"),
        "metrics" => go(app, "#/metrics"),
        "search" => {
            show(app);
            if let Some(w) = app.get_webview_window(MAIN) {
                let _ = w.eval("document.querySelector('#searchBtn') && document.querySelector('#searchBtn').click()");
            }
        }
        "reload" => {
            if let Some(w) = app.get_webview_window(MAIN) {
                let _ = w.eval("location.reload()");
            }
        }
        "data" => {
            let _ = Command::new("open").arg(data_dir()).spawn();
        }
        "tray-open" => show(app),
        "tray-new" => go(app, "#/floor"),
        "tray-quit" => app.exit(0),
        _ => {}
    }
}

fn tray(app: &AppHandle) -> tauri::Result<()> {
    let open = MenuItem::with_id(app, "tray-open", "Open Khinetic", true, None::<&str>)?;
    let home = MenuItem::with_id(app, "tray-new", "Home", true, None::<&str>)?;
    let quit = MenuItem::with_id(app, "tray-quit", "Quit Khinetic", true, None::<&str>)?;
    let m = Menu::with_items(app, &[&open, &home, &PredefinedMenuItem::separator(app)?, &quit])?;
    let icon = tauri::image::Image::from_bytes(include_bytes!("../tray.png"))?;
    TrayIconBuilder::with_id("main")
        .icon(icon)
        .icon_as_template(true)
        .tooltip("Khinetic")
        .menu(&m)
        .show_menu_on_left_click(false)
        .on_tray_icon_event(|t, ev| {
            if let TrayIconEvent::Click { button: MouseButton::Left, button_state: MouseButtonState::Up, .. } = ev {
                show(t.app_handle());
            }
        })
        .build(app)?;
    Ok(())
}

pub fn run() {
    let app = tauri::Builder::default()
        .manage(Server::default())
        .invoke_handler(tauri::generate_handler![notify])
        .menu(|app| menu(app))
        .on_menu_event(|app, ev| on_menu(app, ev.id().as_ref()))
        .setup(|app| {
            let handle = app.handle().clone();
            build_window(&handle)?;
            tray(&handle)?;
            boot(handle);
            Ok(())
        })
        .on_window_event(|w, ev| {
            if let WindowEvent::CloseRequested { api, .. } = ev {
                if w.label() == MAIN {
                    api.prevent_close();
                    let _ = w.hide();
                }
            }
        })
        .build(tauri::generate_context!())
        .expect("error while building Khinetic");
    app.run(|app, ev| match ev {
        RunEvent::Reopen { .. } => show(app),
        RunEvent::Exit => stop_server(app),
        _ => {}
    });
}
