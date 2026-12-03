use std::sync::Mutex;
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::Duration;

use tauri::menu::MenuItem;
use tauri::{AppHandle, Manager, Wry};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind};
use tauri_plugin_updater::UpdaterExt;

use crate::{MAIN, Server, get, lock, notice, origin, stop_server};

const FIRST_CHECK: Duration = Duration::from_secs(90);
const EVERY: Duration = Duration::from_secs(6 * 3600);
const WAIT_FOR_AGENTS: Duration = Duration::from_secs(30);

pub const MENU_ID: &str = "update";
const CHECK_LABEL: &str = "Check for Updates…";
const CHECKING_LABEL: &str = "Checking for Updates…";

#[derive(Default)]
pub struct Updates {
    ready: Mutex<Option<String>>,
    busy: AtomicBool,
    restarting: AtomicBool,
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
    if !enabled() {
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
        Some(_) => restart_when_idle(&app),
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

fn ask_restart(app: &AppHandle, version: &str) -> bool {
    dialog(app, "The update is installed. Restart Khinetic now to use it, or later from the Khinetic menu. If agents are working, Khinetic waits for them to finish.")
        .title(format!("Khinetic {version} is ready"))
        .kind(MessageDialogKind::Info)
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Restart Now".into(),
            "Later".into(),
        ))
        .blocking_show()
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
        update
            .download_and_install(|_, _| {}, || {})
            .await
            .map_err(|e| e.to_string())?;
        Ok(Some(update.version))
    });
    st.busy.store(false, Ordering::SeqCst);
    match found {
        Ok(Some(version)) => {
            *lock(&st.ready) = Some(version.clone());
            set_item(app, &format!("Restart to Update to {version}"), true);
            if manual {
                if ask_restart(app, &version) {
                    restart_when_idle(app);
                }
            } else {
                notice::show(
                    &format!("Khinetic {version} is ready"),
                    "Restart Khinetic from its menu to use it, or it updates the next time you open it.",
                    "",
                );
            }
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
            if manual {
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

fn working_agents(app: &AppHandle) -> usize {
    if lock(&app.state::<Server>().child).is_none() {
        return 0;
    }
    origin(app)
        .and_then(|o| o.port())
        .and_then(|port| get(port, "/api/floor"))
        .map(|body| count_working(&body))
        .unwrap_or(0)
}

fn count_working(floor: &str) -> usize {
    floor.matches(r#""state":"working""#).count()
}

fn restart_when_idle(app: &AppHandle) {
    let st = app.state::<Updates>();
    if st.restarting.swap(true, Ordering::SeqCst) {
        return;
    }
    let mut told = false;
    loop {
        let n = working_agents(app);
        if n == 0 {
            break;
        }
        if !told {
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
    stop_server(app);
    app.restart();
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn counts_working_agents() {
        let floor = r#"[{"agents":[{"state":"working"},{"state":"idle"}]},{"agents":[{"state":"working"}]}]"#;
        assert_eq!(count_working(floor), 2);
        assert_eq!(count_working("[]"), 0);
    }
}
