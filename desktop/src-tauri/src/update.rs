use std::io::Write;
use std::path::Path;
use std::sync::Mutex;
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::{Duration, Instant};

use serde_json::json;

use tauri::menu::MenuItem;
use tauri::{AppHandle, Manager, Wry};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind, MessageDialogResult};
use tauri_plugin_updater::UpdaterExt;

use crate::{
    MAIN, Server, data_dir, get, lock, notice, origin, report, rollback, same_origin, stop_server,
};

const FIRST_CHECK: Duration = Duration::from_secs(90);
const EVERY: Duration = Duration::from_secs(6 * 3600);
const WAIT_FOR_AGENTS: Duration = Duration::from_secs(30);
const UNKNOWN_LIMIT: u32 = 10;
const LOCAL_BUILD: Option<&str> = option_env!("KHINETIC_LOCAL_BUILD");
const PROGRESS_EVERY: Duration = Duration::from_millis(250);
const RESTART_PAUSE: Duration = Duration::from_secs(2);
const COUNTDOWN: Duration = Duration::from_secs(10);
const HOLD_FOR: Duration = Duration::from_secs(3);
const TICK: Duration = Duration::from_millis(250);
const NOTES_SHOWN: usize = 8;
const RESTORE: &str = "Restore";
const NOT_NOW: &str = "Not Now";

pub const MENU_ID: &str = "update";
const CHECK_LABEL: &str = "Check for Updates…";
const CHECKING_LABEL: &str = "Checking for Updates…";

#[derive(Default)]
pub struct Updates {
    ready: Mutex<Option<String>>,
    busy: AtomicBool,
    restarting: AtomicBool,
    now: AtomicBool,
    later: AtomicBool,
    hold: Mutex<Option<Instant>>,
    item: Mutex<Option<MenuItem<Wry>>>,
}

pub fn menu_item(app: &AppHandle) -> tauri::Result<MenuItem<Wry>> {
    let item = MenuItem::with_id(app, MENU_ID, CHECK_LABEL, enabled(), None::<&str>)?;
    *lock(&app.state::<Updates>().item) = Some(item.clone());
    Ok(item)
}

fn enabled() -> bool {
    notice::available()
}

pub fn spawn(app: AppHandle) {
    if !enabled() || LOCAL_BUILD.is_some() {
        return;
    }
    std::thread::spawn(move || {
        std::thread::sleep(FIRST_CHECK);
        loop {
            check(&app, false);
            std::thread::sleep(EVERY);
        }
    });
}

pub fn on_menu(app: &AppHandle) {
    let app = app.clone();
    let ready = lock(&app.state::<Updates>().ready).clone();
    std::thread::spawn(move || match ready {
        Some(_) => restart_when_idle(&app, false),
        None => check(&app, true),
    });
}

fn set_item(app: &AppHandle, text: &str, enabled: bool) {
    if let Some(item) = lock(&app.state::<Updates>().item).as_ref() {
        let _ = item.set_text(text);
        let _ = item.set_enabled(enabled);
    }
}

fn dialog(app: &AppHandle, body: &str) -> tauri_plugin_dialog::MessageDialogBuilder<Wry> {
    let d = app.dialog().message(body);
    match app.get_webview_window(MAIN) {
        Some(w) => {
            let _ = w.show();
            let _ = w.unminimize();
            let _ = w.set_focus();
            d.parent(&w)
        }
        None => d,
    }
}

fn tell(app: &AppHandle, title: &str, body: &str, kind: MessageDialogKind) {
    dialog(app, body).title(title).kind(kind).blocking_show();
}

fn show_in_app(app: &AppHandle, state: serde_json::Value) {
    if let Some(w) = app.get_webview_window(MAIN) {
        let _ = w.eval(format!("window.khUpdate && window.khUpdate({state})"));
    }
}

struct Progress {
    got: u64,
    total: Option<u64>,
    shown: Option<Instant>,
}

impl Progress {
    fn add(&mut self, chunk: usize, total: Option<u64>) -> bool {
        self.got += chunk as u64;
        self.total = total.filter(|&t| t > 0);
        let due = self.shown.is_none_or(|t| t.elapsed() >= PROGRESS_EVERY);
        if due {
            self.shown = Some(Instant::now());
        }
        due
    }

    fn percent(&self) -> Option<u64> {
        self.total.map(|t| (self.got * 100 / t).min(100))
    }
}

fn check(app: &AppHandle, manual: bool) {
    let st = app.state::<Updates>();
    if lock(&st.ready).is_some() || st.busy.swap(true, Ordering::SeqCst) {
        return;
    }
    set_item(app, CHECKING_LABEL, false);
    let found = tauri::async_runtime::block_on(async {
        let Some(update) = app
            .updater()
            .map_err(|e| e.to_string())?
            .check()
            .await
            .map_err(|e| e.to_string())?
        else {
            return Ok::<_, String>(None);
        };
        let version = update.version.clone();
        let data = data_dir();
        if data
            .as_deref()
            .and_then(rollback::failed)
            .is_some_and(|f| f.version == version)
            && !(manual && try_again(app, &version))
        {
            return Err(String::new());
        }
        if let Some(local) = LOCAL_BUILD
            && !replace_local(app, local, &version, update.body.as_deref())
        {
            return Err(String::new());
        }
        let mut p = Progress { got: 0, total: None, shown: None };
        show_in_app(app, json!({"state": "downloading", "version": version, "got": 0}));
        set_item(app, "Downloading Update…", false);
        if let (Some(bundle), Some(data)) = (rollback::bundle(), data.as_deref())
            && let Err(e) = rollback::keep(&bundle, data, &running(app), &version)
        {
            note(data, &format!("couldn't keep a copy of this version before updating: {e}"));
        }
        let res = update
            .download_and_install(
                |chunk, total| {
                    if !p.add(chunk, total) {
                        return;
                    }
                    show_in_app(app, json!({"state": "downloading", "version": version, "got": p.got, "total": p.total}));
                    if let Some(pct) = p.percent() {
                        set_item(app, &format!("Downloading Update… {pct}%"), false);
                    }
                },
                || {
                    show_in_app(app, json!({"state": "installing", "version": version}));
                    set_item(app, "Installing Update…", false);
                },
            )
            .await;
        if let Err(e) = res {
            if let Some(data) = data.as_deref() {
                rollback::cancel(data);
            }
            show_in_app(app, json!({"state": "idle"}));
            return Err(e.to_string());
        }
        Ok(Some(update.version))
    });
    st.busy.store(false, Ordering::SeqCst);
    match found {
        Ok(Some(version)) => {
            *lock(&st.ready) = Some(version.clone());
            set_item(app, &format!("Restart to Update to {version}"), true);
            restart_when_idle(app, true);
        }
        Ok(None) => {
            set_item(app, CHECK_LABEL, true);
            if manual {
                tell(
                    app,
                    "You're up to date",
                    &format!(
                        "Khinetic {} is the newest version.",
                        app.package_info().version
                    ),
                    MessageDialogKind::Info,
                );
            }
        }
        Err(e) => {
            set_item(app, CHECK_LABEL, true);
            if manual && !e.is_empty() {
                tell(
                    app,
                    "Couldn't check for updates",
                    &format!("{e}\n\nCheck your internet connection and try again."),
                    MessageDialogKind::Warning,
                );
            }
        }
    }
}

fn running(app: &AppHandle) -> String {
    LOCAL_BUILD.map_or_else(|| app.package_info().version.to_string(), str::to_string)
}

fn note(data: &Path, line: &str) {
    if let Ok(mut f) = std::fs::OpenOptions::new()
        .create(true)
        .append(true)
        .open(data.join("desktop.log"))
    {
        let _ = writeln!(f, "update: {line}");
    }
}

fn try_again(app: &AppHandle, version: &str) -> bool {
    dialog(
        app,
        &format!("Khinetic {version} didn't start on this Mac last time, so the version before it was put back."),
    )
    .title(format!("Try Khinetic {version} again?"))
    .kind(MessageDialogKind::Warning)
    .buttons(MessageDialogButtons::OkCancelCustom(
        "Try Again".into(),
        "Not Now".into(),
    ))
    .blocking_show()
}

pub fn started(app: &AppHandle) {
    let Some(data) = data_dir() else { return };
    let Some(f) = rollback::started(&data, &app.package_info().version.to_string()) else {
        return;
    };
    let data_line = if f.restored {
        "Your data is back to the copy made just before the update. What was there before that is saved as a safety copy in Settings → Backups."
    } else {
        "Your projects and chats are still here."
    };
    tell(
        app,
        &format!("Khinetic {} didn't start", f.version),
        &format!(
            "Khinetic {} was put back. {data_line}\n\nKhinetic won't install {} by itself again. Details are in desktop.log in your data folder.",
            f.from, f.version
        ),
        MessageDialogKind::Warning,
    );
}

pub fn recover(app: &AppHandle, problem: &str) {
    let Some(data) = data_dir() else {
        report(app, problem);
        return;
    };
    if let Some(t) = rollback::trial(&data, &app.package_info().version.to_string()) {
        note(&data, &format!("{} didn't start: {problem}", t.version));
        let done = rollback::bundle()
            .ok_or_else(|| "Khinetic isn't running from an app".to_string())
            .and_then(|b| rollback::put_back(&b, &data, &t));
        match done {
            Ok(()) => {
                note(&data, &format!("put {} back", t.from));
                app.restart();
            }
            Err(e) => {
                note(&data, &format!("couldn't put {} back: {e}", t.from));
                report(
                    app,
                    &format!("{problem}\n\nKhinetic {} couldn't be put back: {e}", t.from),
                );
            }
        }
        return;
    }
    if let Some(f) = rollback::failed(&data).filter(|f| !f.told && !f.restored)
        && let Some(backup) = rollback::backup_before(&data, &f)
        && offer_backup(app, &f.version)
    {
        match rollback::restore_on_start(&data, &f, &backup) {
            Ok(()) => app.restart(),
            Err(e) => note(&data, &format!("couldn't restore {backup}: {e}")),
        }
    }
    report(app, problem);
}

fn offer_backup(app: &AppHandle, version: &str) -> bool {
    dialog(
        app,
        &format!("Khinetic {version} didn't start, and the version before it can't open your data now. You can go back to the copy made just before the update. Your current data is saved as a safety copy first."),
    )
    .title("Restore your data from before the update?")
    .kind(MessageDialogKind::Warning)
    .buttons(MessageDialogButtons::OkCancelCustom(
        NOT_NOW.into(),
        RESTORE.into(),
    ))
    .blocking_show_with_result()
        == MessageDialogResult::Custom(RESTORE.into())
}

fn whats_new(notes: Option<&str>) -> String {
    let lines: Vec<&str> = notes
        .unwrap_or_default()
        .lines()
        .map(str::trim)
        .filter(|l| !l.is_empty())
        .collect();
    if lines.is_empty() {
        return String::new();
    }
    let shown: Vec<String> = lines
        .iter()
        .take(NOTES_SHOWN)
        .map(|l| l.strip_prefix("- ").map_or_else(|| l.to_string(), |t| format!("• {t}")))
        .collect();
    let more = if lines.len() > NOTES_SHOWN { "\n…" } else { "" };
    format!("\n\nWhat's new:\n{}{more}", shown.join("\n"))
}

fn replace_local(app: &AppHandle, local: &str, version: &str, notes: Option<&str>) -> bool {
    dialog(
        app,
        &format!(
            "This is a local build ({local}). Installing Khinetic {version} replaces it, and changes that aren't in that release go away.{}",
            whats_new(notes)
        ),
    )
    .title("Replace your local build?")
    .kind(MessageDialogKind::Warning)
    .buttons(MessageDialogButtons::OkCancelCustom(
        "Install".into(),
        "Keep Local Build".into(),
    ))
    .blocking_show()
}

fn working_agents(app: &AppHandle) -> Option<usize> {
    if lock(&app.state::<Server>().child).is_none() {
        return Some(0);
    }
    origin(app)
        .and_then(|o| o.port())
        .and_then(|port| get(port, "/api/floor"))
        .map(|body| count_working(&body))
}

#[derive(Default)]
struct IdleCheck {
    unknown: u32,
}

impl IdleCheck {
    fn idle(&mut self, working: Option<usize>) -> bool {
        match working {
            Some(n) => {
                self.unknown = 0;
                n == 0
            }
            None => {
                self.unknown += 1;
                self.unknown >= UNKNOWN_LIMIT
            }
        }
    }
}

fn count_working(floor: &str) -> usize {
    floor.matches(r#""state":"working""#).count()
}

fn restart_when_idle(app: &AppHandle, countdown: bool) {
    let st = app.state::<Updates>();
    if st.restarting.swap(true, Ordering::SeqCst) {
        st.now.store(true, Ordering::SeqCst);
        return;
    }
    st.now.store(false, Ordering::SeqCst);
    st.later.store(false, Ordering::SeqCst);
    *lock(&st.hold) = None;
    let version = lock(&st.ready).clone().unwrap_or_default();
    let mut told = false;
    let mut check = IdleCheck::default();
    loop {
        let working = working_agents(app);
        if check.idle(working) {
            if countdown && !count_down(app, &version) {
                st.restarting.store(false, Ordering::SeqCst);
                show_in_app(app, json!({"state": "ready", "version": version}));
                return;
            }
            let after = working_agents(app);
            if after.is_none_or(|n| n == 0) {
                break;
            }
            continue;
        }
        let n = working.unwrap_or(0);
        show_in_app(app, json!({"state": "waiting", "version": version, "working": n}));
        if !told && n > 0 {
            told = true;
            notice::show(
                "Khinetic will restart soon",
                &format!(
                    "{n} agent{} still working. Khinetic restarts when they finish.",
                    if n == 1 { " is" } else { "s are" }
                ),
                "",
            );
        }
        std::thread::sleep(WAIT_FOR_AGENTS);
    }
    show_in_app(app, json!({"state": "restarting", "version": version}));
    std::thread::sleep(RESTART_PAUSE);
    stop_server(app);
    app.restart();
}

fn count_down(app: &AppHandle, version: &str) -> bool {
    let st = app.state::<Updates>();
    let mut deadline = Instant::now() + COUNTDOWN;
    let mut shown = Instant::now() - Duration::from_secs(1);
    loop {
        if st.later.swap(false, Ordering::SeqCst) {
            return false;
        }
        if st.now.swap(false, Ordering::SeqCst) {
            return true;
        }
        let held = lock(&st.hold).filter(|&h| h > Instant::now());
        if let Some(h) = held {
            deadline = deadline.max(h);
        }
        let left = deadline.saturating_duration_since(Instant::now());
        if left.is_zero() {
            return true;
        }
        if shown.elapsed() >= Duration::from_secs(1) {
            shown = Instant::now();
            show_in_app(
                app,
                json!({"state": "countdown", "version": version, "seconds": left.as_secs_f64().ceil() as u64, "held": held.is_some()}),
            );
        }
        std::thread::sleep(TICK);
    }
}

#[tauri::command]
pub fn update_reply(webview: tauri::Webview, action: String) {
    let app = webview.app_handle().clone();
    if !matches!((origin(&app), webview.url()), (Some(o), Ok(u)) if same_origin(&o, &u)) {
        return;
    }
    let st = app.state::<Updates>();
    match action.as_str() {
        "hold" => *lock(&st.hold) = Some(Instant::now() + HOLD_FOR),
        "later" => st.later.store(true, Ordering::SeqCst),
        "now" if lock(&st.ready).is_some() => {
            if st.restarting.load(Ordering::SeqCst) {
                st.now.store(true, Ordering::SeqCst);
            } else {
                std::thread::spawn(move || restart_when_idle(&app, false));
            }
        }
        _ => {}
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn progress_throttles_and_caps_percent() {
        let mut p = Progress { got: 0, total: None, shown: None };
        assert!(p.add(10, Some(40)));
        assert!(!p.add(10, Some(40)));
        assert_eq!(p.percent(), Some(50));
        p.add(100, Some(40));
        assert_eq!(p.percent(), Some(100));
        p.add(1, None);
        assert_eq!(p.percent(), None);
    }

    #[test]
    fn silent_server_is_not_idle_right_away() {
        let mut c = IdleCheck::default();
        assert!(c.idle(Some(0)));
        assert!(!c.idle(Some(1)));
        for _ in 1..UNKNOWN_LIMIT {
            assert!(!c.idle(None));
        }
        assert!(c.idle(None));
        assert!(!c.idle(Some(2)));
        assert!(!c.idle(None));
    }

    #[test]
    fn notes_are_listed_and_capped() {
        assert_eq!(whats_new(None), "");
        assert_eq!(whats_new(Some("\n \n")), "");
        assert_eq!(whats_new(Some("- One\n\n- Two\n")), "\n\nWhat's new:\n• One\n• Two");
        let long = whats_new(Some(&"- x\n".repeat(NOTES_SHOWN + 1)));
        assert_eq!(long.matches('•').count(), NOTES_SHOWN);
        assert!(long.ends_with("\n…"));
    }

    #[test]
    fn counts_working_agents() {
        let floor = r#"[{"agents":[{"state":"working"},{"state":"idle"}]},{"agents":[{"state":"working"}]}]"#;
        assert_eq!(count_working(floor), 2);
        assert_eq!(count_working("[]"), 0);
    }
}
