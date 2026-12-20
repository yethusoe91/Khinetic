mod bar;
mod notice;
mod rollback;
mod update;

use std::io::{Read, Write};
use std::net::{TcpListener, TcpStream};
use std::os::unix::process::ExitStatusExt;
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Mutex, MutexGuard};
use std::time::{Duration, Instant};

use tauri::menu::{Menu, MenuItem, PredefinedMenuItem, Submenu};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::webview::{DownloadEvent, NewWindowResponse};
use tauri::{
    AppHandle, Manager, RunEvent, Url, WebviewUrl, WebviewWindow, WebviewWindowBuilder, WindowEvent,
};

const MAIN: &str = "main";
const EXIT_ALREADY_RUNNING: i32 = 3;

#[derive(Default)]
struct Server {
    child: Mutex<Option<Child>>,
    origin: Mutex<Option<Url>>,
    failure: Mutex<Option<String>>,
    exiting: AtomicBool,
}

fn lock<T>(m: &Mutex<T>) -> MutexGuard<'_, T> {
    m.lock().unwrap_or_else(|e| e.into_inner())
}

fn origin(app: &AppHandle) -> Option<Url> {
    lock(&app.state::<Server>().origin).clone()
}

fn home() -> Option<PathBuf> {
    std::env::var_os("HOME")
        .filter(|h| !h.is_empty())
        .map(PathBuf::from)
}

fn data_dir() -> Option<PathBuf> {
    if let Some(d) = std::env::var_os("KHINETIC_DATA").filter(|d| !d.is_empty()) {
        return Some(PathBuf::from(d));
    }
    home().map(|h| h.join(".khinetic"))
}

fn reap(mut cmd: Command) {
    if let Ok(mut child) = cmd
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
    {
        std::thread::spawn(move || {
            let _ = child.wait();
        });
    }
}

fn port_of(url: &str) -> Option<u16> {
    let u = Url::parse(url.trim()).ok()?;
    u.port_or_known_default()
}

fn get(port: u16, path: &str) -> Option<String> {
    request(port, "GET", path, None)
}

fn request(port: u16, method: &str, path: &str, body: Option<&str>) -> Option<String> {
    let mut s =
        TcpStream::connect_timeout(&([127, 0, 0, 1], port).into(), Duration::from_millis(400))
            .ok()?;
    let _ = s.set_read_timeout(Some(Duration::from_secs(2)));
    let req = match body {
        Some(b) => format!(
            "{method} {path} HTTP/1.0\r\nHost: localhost:{port}\r\nContent-Type: application/json\r\nContent-Length: {}\r\n\r\n{b}",
            b.len()
        ),
        None => format!("{method} {path} HTTP/1.0\r\nHost: localhost:{port}\r\n\r\n"),
    };
    s.write_all(req.as_bytes()).ok()?;
    let mut raw = Vec::new();
    s.take(8 << 20).read_to_end(&mut raw).ok()?;
    let text = String::from_utf8_lossy(&raw);
    if !(text.starts_with("HTTP/1.0 200") || text.starts_with("HTTP/1.1 200")) {
        return None;
    }
    text.split_once("\r\n\r\n")
        .map(|(_, body)| body.to_string())
}

fn alive(port: u16) -> bool {
    get(port, "/api/meta")
        .is_some_and(|body| body.contains(r#""columns":["todo","doing","qa","done"]"#))
}

fn lock_is_free(dir: &Path) -> bool {
    let Ok(f) = std::fs::OpenOptions::new()
        .read(true)
        .write(true)
        .open(dir.join("khinetic.lock"))
    else {
        return true;
    };
    match f.try_lock() {
        Ok(()) => {
            let _ = f.unlock();
            true
        }
        Err(_) => false,
    }
}

fn plist_arg(plist: &str, flag: &str) -> Option<String> {
    let key = format!("<string>{flag}</string>");
    let rest = &plist[plist.find(&key)? + key.len()..];
    let start = rest.find("<string>")? + "<string>".len();
    let end = rest[start..].find("</string>")?;
    Some(rest[start..start + end].trim().to_string())
}

fn agent_port(plist: &str, dir: &Path, default_dir: Option<&Path>) -> Option<u16> {
    let data = plist_arg(plist, "-data")
        .map(PathBuf::from)
        .or_else(|| default_dir.map(Path::to_path_buf))?;
    if data != dir {
        return None;
    }
    let addr = plist_arg(plist, "-addr").unwrap_or_else(|| "127.0.0.1:7790".into());
    addr.rsplit_once(':')?.1.parse().ok()
}

fn launch_agent_port(dir: &Path) -> Option<u16> {
    let home = home()?;
    let plist =
        std::fs::read_to_string(home.join("Library/LaunchAgents/dev.khinetic.plist")).ok()?;
    let port = agent_port(&plist, dir, Some(&home.join(".khinetic")))?;
    alive(port).then_some(port)
}

fn running_port(dir: &Path) -> Option<u16> {
    if let Some(p) = launch_agent_port(dir) {
        return Some(p);
    }
    if lock_is_free(dir) {
        return None;
    }
    let url = std::fs::read_to_string(dir.join("url")).ok()?;
    let port = port_of(&url)?;
    alive(port).then_some(port)
}

const HOME_PORT: u16 = 7790;

fn free_port() -> u16 {
    [HOME_PORT, 0]
        .into_iter()
        .find_map(|p| {
            TcpListener::bind(("127.0.0.1", p))
                .and_then(|l| l.local_addr())
                .ok()
        })
        .map(|a| a.port())
        .unwrap_or(HOME_PORT)
}

fn login_path() -> Option<String> {
    let shell = std::env::var("SHELL").unwrap_or_else(|_| "/bin/zsh".into());
    let child = Command::new(shell)
        .args(["-l", "-c", "printf '\\n%s' \"$PATH\""])
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    let pid = child.id();
    let (tx, rx) = std::sync::mpsc::channel();
    std::thread::spawn(move || {
        let _ = tx.send(child.wait_with_output());
    });
    let Ok(Ok(out)) = rx.recv_timeout(Duration::from_secs(4)) else {
        let _ = Command::new("kill")
            .args(["-KILL", &pid.to_string()])
            .status();
        return None;
    };
    let text = String::from_utf8_lossy(&out.stdout);
    let path = text.lines().last().unwrap_or("").trim().to_string();
    (path.contains('/')).then_some(path)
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

enum StartError {
    Blocked(String),
    Broken(String),
}

const SIGHUP: i32 = 1;
const SIGINT: i32 = 2;
const SIGTERM: i32 = 15;

fn asked_to_stop(st: std::process::ExitStatus) -> bool {
    st.success() || matches!(st.signal(), Some(SIGHUP | SIGINT | SIGTERM))
}

const START_LIMIT: Duration = Duration::from_secs(120);

fn start_server(dir: &Path) -> Result<Start, StartError> {
    use StartError::{Blocked, Broken};
    if let Some(p) = running_port(dir) {
        return Ok(Start::Running(p));
    }
    let bin = sidecar()
        .ok_or_else(|| Broken("The Khinetic server is missing from the app bundle.".into()))?;
    std::fs::create_dir_all(dir).map_err(|e| Blocked(e.to_string()))?;
    let port = free_port();
    let log_path = dir.join("desktop.log");
    if std::fs::metadata(&log_path).is_ok_and(|m| m.len() > 8 << 20) {
        let _ = std::fs::remove_file(&log_path);
    }
    let log = std::fs::OpenOptions::new()
        .create(true)
        .append(true)
        .open(&log_path)
        .map_err(|e| Blocked(e.to_string()))?;
    let mut cmd = Command::new(bin);
    cmd.args(["-addr", &format!("127.0.0.1:{port}"), "-data"])
        .arg(dir)
        .args([
            "-host",
            "localhost",
            "-parent",
            &std::process::id().to_string(),
        ])
        .stdin(Stdio::null())
        .stdout(log.try_clone().map_err(|e| Blocked(e.to_string()))?)
        .stderr(log);
    if let Some(path) = login_path() {
        cmd.env("PATH", path);
    }
    let mut child = cmd
        .spawn()
        .map_err(|e| Broken(format!("Couldn't start the server: {e}")))?;
    let end = Instant::now() + START_LIMIT;
    while Instant::now() < end {
        if let Ok(Some(st)) = child.try_wait() {
            if st.code() == Some(EXIT_ALREADY_RUNNING) {
                let wait = Instant::now() + Duration::from_secs(12);
                while Instant::now() < wait {
                    if let Some(p) = running_port(dir) {
                        return Ok(Start::Running(p));
                    }
                    std::thread::sleep(Duration::from_millis(300));
                }
                return Err(Blocked("Another Khinetic is using this data folder but isn't answering. Quit it and try again.".into()));
            }
            let msg = format!(
                "The server stopped ({st}). See {}",
                dir.join("desktop.log").display()
            );
            return Err(if asked_to_stop(st) { Blocked(msg) } else { Broken(msg) });
        }
        if alive(port) {
            std::thread::sleep(Duration::from_millis(200));
            if matches!(child.try_wait(), Ok(None)) {
                return Ok(Start::Spawned(port, child));
            }
            return Err(Blocked("Another program took Khinetic's port. Open Khinetic again.".into()));
        }
        std::thread::sleep(Duration::from_millis(150));
    }
    let _ = child.kill();
    let _ = child.wait();
    Err(Broken("The server took too long to start.".into()))
}

fn stop_server(app: &AppHandle) {
    let state = app.state::<Server>();
    state.exiting.store(true, Ordering::SeqCst);
    let Some(mut child) = lock(&state.child).take() else {
        return;
    };
    for w in app.webview_windows().values() {
        let _ = w.hide();
    }
    let _ = Command::new("kill")
        .args(["-TERM", &child.id().to_string()])
        .status();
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
    a.scheme() == b.scheme()
        && a.port_or_known_default() == b.port_or_known_default()
        && is_local(a)
        && is_local(b)
}

fn is_local(u: &Url) -> bool {
    matches!(u.host_str(), Some(h) if h == "localhost" || h == "127.0.0.1" || h.ends_with(".localhost"))
}

fn open_external(u: &Url) {
    if matches!(u.scheme(), "http" | "https" | "mailto") {
        let mut cmd = Command::new("open");
        cmd.arg(u.as_str());
        reap(cmd);
    }
}

fn safe_name(name: &str) -> String {
    let clean: String = name
        .chars()
        .map(|c| {
            if c == '/' || c == '\\' || c == ':' || c.is_control() {
                '-'
            } else {
                c
            }
        })
        .collect();
    let clean = clean.trim().trim_start_matches('.').to_string();
    if clean.is_empty() {
        "download".into()
    } else {
        clean.chars().take(200).collect()
    }
}

fn unique_download(name: &str) -> Option<PathBuf> {
    let dir = home()?.join("Downloads");
    let name = safe_name(name);
    let first = dir.join(&name);
    if !first.exists() {
        return Some(first);
    }
    let (stem, ext) = match name.rsplit_once('.') {
        Some((s, e)) if !s.is_empty() => (s.to_string(), format!(".{e}")),
        _ => (name.clone(), String::new()),
    };
    (2..1000)
        .map(|i| dir.join(format!("{stem} {i}{ext}")))
        .find(|p| !p.exists())
}

const INIT: &str = r##"
(() => {
  document.documentElement.classList.add("native-mac");
  const ipc = window.__TAURI_INTERNALS__;
  if (!ipc || location.protocol !== "http:") return;
  class NativeNotification {
    static permission = "granted";
    static requestPermission() { return Promise.resolve("granted"); }
    constructor(title, opts = {}) { ipc.invoke("notify", { title: String(title), body: String(opts.body || ""), target: String((opts.data && opts.data.href) || "") }).catch(() => {}); }
    close() {}
  }
  window.Notification = NativeNotification;
  window.addEventListener("DOMContentLoaded", () => {
    const css = document.createElement("style");
    css.textContent = "#side { padding-top: 46px !important; } #notifyBtn { display: none !important; } body.side-mini { grid-template-columns: 84px minmax(0, 1fr) !important; } @media (max-width: 900px) { #menuBtn { left: 84px !important; } }";
    document.head.append(css);
    const d = document.createElement("div");
    d.setAttribute("data-tauri-drag-region", "");
    d.style.cssText = "position:fixed;top:0;left:0;right:0;height:24px;z-index:34";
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
        .on_page_load(|w, payload| {
            if payload.event() == tauri::webview::PageLoadEvent::Finished
                && payload.url().scheme() == "tauri"
            {
                show_failure(w.app_handle());
            }
        })
        .on_navigation(move |u| {
            if matches!(u.scheme(), "tauri" | "about" | "blob") {
                return true;
            }
            match origin(&nav_handle) {
                Some(o) if same_origin(&o, u) => true,
                _ => {
                    open_external(u);
                    false
                }
            }
        })
        .on_new_window(move |u, _| {
            match origin(&handle) {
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
                    .or_else(|| {
                        url.path_segments()
                            .and_then(|mut s| s.next_back().map(str::to_string))
                    })
                    .unwrap_or_default();
                match unique_download(&name) {
                    Some(p) => *destination = p,
                    None => return false,
                }
            }
            true
        })
        .build()
}

#[tauri::command]
fn notify(webview: tauri::Webview, title: String, body: String, target: Option<String>) {
    let app = webview.app_handle();
    let ok = match (origin(app), webview.url()) {
        (Some(o), Ok(u)) => same_origin(&o, &u),
        _ => false,
    };
    if !ok {
        return;
    }
    let state = app.state::<Notifier>();
    let mut last = lock(&state.last);
    if last.is_some_and(|t| t.elapsed() < Duration::from_millis(400)) {
        return;
    }
    *last = Some(Instant::now());
    let clip = |t: &str, max: usize| {
        t.chars()
            .filter(|c| !c.is_control() || *c == '\n')
            .take(max)
            .collect::<String>()
    };
    notice::show(
        &clip(&title, 120),
        &clip(&body, 300),
        target.as_deref().unwrap_or(""),
    );
}

#[tauri::command]
async fn notify_status(webview: tauri::Webview) -> Option<bool> {
    let app = webview.app_handle();
    let ok = matches!((origin(app), webview.url()), (Some(o), Ok(u)) if same_origin(&o, &u));
    if !ok {
        return None;
    }
    tauri::async_runtime::spawn_blocking(notice::allowed)
        .await
        .ok()
        .flatten()
}

#[tauri::command]
fn notify_settings(webview: tauri::Webview) {
    let app = webview.app_handle();
    if matches!((origin(app), webview.url()), (Some(o), Ok(u)) if same_origin(&o, &u)) {
        notice::open_settings();
    }
}

#[tauri::command]
fn set_zoom(webview: tauri::Webview, scale: f64) {
    let app = webview.app_handle();
    if !matches!((origin(app), webview.url()), (Some(o), Ok(u)) if same_origin(&o, &u)) {
        return;
    }
    let _ = webview.set_zoom(scale.clamp(0.8, 1.5));
}

#[derive(Default)]
struct Notifier {
    last: Mutex<Option<Instant>>,
}

fn show(app: &AppHandle) {
    let _ = app.show();
    if let Some(w) = app.get_webview_window(MAIN) {
        let _ = w.unminimize();
        let _ = w.show();
        let _ = w.set_focus();
    }
}

fn go(app: &AppHandle, hash: &str) {
    show(app);
    if let (Some(w), Ok(arg)) = (app.get_webview_window(MAIN), serde_json::to_string(hash)) {
        let _ = w.eval(format!("location.hash = {arg}"));
    }
}

fn report(app: &AppHandle, msg: &str) {
    *lock(&app.state::<Server>().failure) = Some(msg.to_string());
    show_failure(app);
}

fn show_failure(app: &AppHandle) {
    let Some(msg) = lock(&app.state::<Server>().failure).clone() else {
        return;
    };
    if let Some(w) = app.get_webview_window(MAIN) {
        let arg = serde_json::to_string(&msg).unwrap_or_else(|_| "\"\"".into());
        let _ = w.eval(format!(
            "window.khineticFailed && window.khineticFailed({arg})"
        ));
    }
}

fn boot(app: AppHandle) {
    std::thread::spawn(move || {
        let started = match data_dir() {
            Some(dir) => start_server(&dir),
            None => Err(StartError::Blocked(
                "HOME is not set, so Khinetic can't find its data folder.".into(),
            )),
        };
        match started {
            Ok(start) => {
                let state = app.state::<Server>();
                let port = match start {
                    Start::Running(p) => p,
                    Start::Spawned(p, mut child) => {
                        let mut slot = lock(&state.child);
                        if state.exiting.load(Ordering::SeqCst) {
                            drop(slot);
                            let _ = child.kill();
                            let _ = child.wait();
                            return;
                        }
                        *slot = Some(child);
                        p
                    }
                };
                let Ok(url) = Url::parse(&format!("http://localhost:{port}/")) else {
                    return;
                };
                *lock(&state.origin) = Some(url.clone());
                if let Some(w) = app.get_webview_window(MAIN) {
                    let _ = w.navigate(url);
                }
                update::started(&app);
            }
            Err(StartError::Blocked(e)) => report(&app, &e),
            Err(StartError::Broken(e)) => {
                if !app.state::<Server>().exiting.load(Ordering::SeqCst) {
                    update::recover(&app, &e);
                }
            }
        }
    });
}

fn menu(app: &AppHandle) -> tauri::Result<Menu<tauri::Wry>> {
    let settings = MenuItem::with_id(app, "settings", "Settings…", true, Some("CmdOrCtrl+,"))?;
    let home = MenuItem::with_id(app, "home", "Home", true, Some("CmdOrCtrl+Shift+H"))?;
    let garden = MenuItem::with_id(app, "garden", "Garden", true, Some("CmdOrCtrl+Shift+G"))?;
    let summary = MenuItem::with_id(app, "summary", "Summary", true, Some("CmdOrCtrl+Shift+S"))?;
    let metrics = MenuItem::with_id(app, "metrics", "Metrics", true, Some("CmdOrCtrl+Shift+M"))?;
    let search = MenuItem::with_id(app, "search", "Search…", true, Some("CmdOrCtrl+K"))?;
    let reload = MenuItem::with_id(app, "reload", "Reload", true, Some("CmdOrCtrl+R"))?;
    let data = MenuItem::with_id(app, "data", "Show Data Folder", true, None::<&str>)?;
    let new_chat = MenuItem::with_id(app, "new-chat", "New Chat", true, Some("CmdOrCtrl+N"))?;
    let new_card = MenuItem::with_id(app, "new-card", "New Card", true, Some("CmdOrCtrl+Shift+N"))?;
    let keys = MenuItem::with_id(app, "shortcuts", "Keyboard Shortcuts", true, Some("CmdOrCtrl+/"))?;
    let file = Submenu::with_items(app, "File", true, &[&new_chat, &new_card])?;
    let app_menu = Submenu::with_items(
        app,
        "Khinetic",
        true,
        &[
            &PredefinedMenuItem::about(app, Some("About Khinetic"), None)?,
            &update::menu_item(app)?,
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
        &[
            &home,
            &garden,
            &summary,
            &metrics,
            &search,
            &PredefinedMenuItem::separator(app)?,
            &reload,
            &PredefinedMenuItem::separator(app)?,
            &PredefinedMenuItem::fullscreen(app, None)?,
        ],
    )?;
    let window = Submenu::with_items(
        app,
        "Window",
        true,
        &[
            &PredefinedMenuItem::minimize(app, None)?,
            &PredefinedMenuItem::maximize(app, None)?,
            &PredefinedMenuItem::separator(app)?,
            &PredefinedMenuItem::close_window(app, None)?,
        ],
    )?;
    let help = Submenu::with_items(app, "Help", true, &[&keys, &data])?;
    Menu::with_items(app, &[&app_menu, &file, &edit, &view, &window, &help])
}

fn on_menu(app: &AppHandle, id: &str) {
    match id {
        "settings" => go(app, "#/settings"),
        "home" => go(app, "#/"),
        "garden" => go(app, "#/floor"),
        "summary" => go(app, "#/summary"),
        "metrics" => go(app, "#/metrics"),
        "search" => {
            show(app);
            if let Some(w) = app.get_webview_window(MAIN) {
                let _ = w.eval("document.querySelector('#searchBtn') && document.querySelector('#searchBtn').click()");
            }
        }
        "new-chat" | "new-card" | "shortcuts" => {
            show(app);
            if let Some(w) = app.get_webview_window(MAIN) {
                let _ = w.eval(&format!("window.khShortcut && window.khShortcut({:?})", id));
            }
        }
        "reload" => {
            if let Some(w) = app.get_webview_window(MAIN) {
                let _ = w.eval("location.reload()");
            }
        }
        "data" => {
            if let Some(dir) = data_dir() {
                let mut cmd = Command::new("open");
                cmd.arg(dir);
                reap(cmd);
            }
        }
        update::MENU_ID => update::on_menu(app),
        id if bar::on_menu(app, id) => {}
        "tray-open" => show(app),
        "tray-quit" => app.exit(0),
        _ => {}
    }
}

fn tray(app: &AppHandle) -> tauri::Result<()> {
    let m = bar::menu(app, &bar::Status::default())?;
    let icon = tauri::image::Image::from_bytes(include_bytes!("../tray.png"))?;
    TrayIconBuilder::with_id("main")
        .icon(icon)
        .icon_as_template(true)
        .tooltip("Khinetic")
        .menu(&m)
        .show_menu_on_left_click(false)
        .on_tray_icon_event(|t, ev| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = ev
            {
                show(t.app_handle());
            }
        })
        .build(app)?;
    Ok(())
}

pub fn run() {
    let app = tauri::Builder::default()
        .manage(Server::default())
        .manage(Notifier::default())
        .manage(update::Updates::default())
        .manage(bar::Bar::default())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .plugin(tauri_plugin_dialog::init())
        .invoke_handler(tauri::generate_handler![
            notify,
            notify_status,
            notify_settings,
            set_zoom,
            update::update_reply
        ])
        .menu(menu)
        .on_menu_event(|app, ev| on_menu(app, ev.id().as_ref()))
        .setup(|app| {
            let handle = app.handle().clone();
            build_window(&handle)?;
            let click = handle.clone();
            notice::setup(&handle, move |hash| {
                if hash.is_empty() {
                    show(&click);
                } else {
                    go(&click, &hash);
                }
            });
            tray(&handle)?;
            season_dock_icon();
            update::spawn(handle.clone());
            bar::spawn(handle.clone());
            boot(handle);
            Ok(())
        })
        .on_window_event(|w, ev| {
            if let WindowEvent::CloseRequested { api, .. } = ev
                && w.label() == MAIN
            {
                api.prevent_close();
                if w.is_fullscreen().unwrap_or(false) {
                    let _ = w.app_handle().hide();
                } else {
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

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_a_crash_counts_as_broken() {
        use std::process::ExitStatus;
        assert!(asked_to_stop(ExitStatus::from_raw(0)));
        assert!(asked_to_stop(ExitStatus::from_raw(SIGTERM)));
        assert!(!asked_to_stop(ExitStatus::from_raw(9)));
        assert!(!asked_to_stop(ExitStatus::from_raw(1 << 8)));
    }

    #[test]
    fn download_names_stay_in_the_folder() {
        assert_eq!(safe_name("../../etc/passwd"), "-..-etc-passwd");
        assert_eq!(safe_name(".."), "download");
        assert_eq!(safe_name(""), "download");
        assert_eq!(safe_name(".hidden"), "hidden");
        assert_eq!(safe_name("report.md"), "report.md");
        assert!(!safe_name("a/b\\c:d").contains(['/', '\\', ':']));
    }

    #[test]
    fn origins_match_only_local_same_port() {
        let o = Url::parse("http://localhost:5000/").unwrap();
        assert!(same_origin(
            &o,
            &Url::parse("http://localhost:5000/#/p/1/chat").unwrap()
        ));
        assert!(!same_origin(
            &o,
            &Url::parse("http://localhost:5001/").unwrap()
        ));
        assert!(!same_origin(
            &o,
            &Url::parse("https://localhost:5000/").unwrap()
        ));
        assert!(!same_origin(
            &o,
            &Url::parse("http://example.com:5000/").unwrap()
        ));
        assert!(!same_origin(
            &o,
            &Url::parse("http://localhost.evil.com:5000/").unwrap()
        ));
    }

    #[test]
    fn launch_agent_port_matches_the_data_folder() {
        let plist = "<array><string>/x/khinetic</string><string>-addr</string>\n    <string>127.0.0.1:7799</string><string>-data</string><string>/Users/me/.khinetic</string></array>";
        assert_eq!(
            agent_port(plist, Path::new("/Users/me/.khinetic"), None),
            Some(7799)
        );
        assert_eq!(agent_port(plist, Path::new("/tmp/other"), None), None);
        let bare = "<array><string>/x/khinetic</string></array>";
        assert_eq!(
            agent_port(
                bare,
                Path::new("/Users/me/.khinetic"),
                Some(Path::new("/Users/me/.khinetic"))
            ),
            Some(7790)
        );
        assert_eq!(
            agent_port(
                bare,
                Path::new("/tmp/other"),
                Some(Path::new("/Users/me/.khinetic"))
            ),
            None
        );
    }

    #[test]
    fn url_file_port() {
        assert_eq!(port_of("http://khinetic.localhost:7799\n"), Some(7799));
        assert_eq!(port_of("nonsense"), None);
    }
}

fn season_dock_icon() {
    use chrono::Datelike;
    use objc2::{AnyThread, MainThreadMarker};
    use objc2_app_kit::{NSApplication, NSImage};
    use objc2_foundation::NSData;
    if chrono::Local::now().month() != 12 {
        return;
    }
    let Some(mtm) = MainThreadMarker::new() else {
        return;
    };
    let data = NSData::with_bytes(include_bytes!("../icons/icon-xmas.png"));
    if let Some(image) = NSImage::initWithData(NSImage::alloc(), &data) {
        unsafe { NSApplication::sharedApplication(mtm).setApplicationIconImage(Some(&image)) };
    }
}
