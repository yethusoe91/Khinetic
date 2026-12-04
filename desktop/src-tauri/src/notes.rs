use std::sync::Mutex;
use std::time::Duration;

use chrono::{DateTime, Local};
use serde_json::Value;
use tauri::menu::{CheckMenuItem, IsMenuItem, Menu, MenuItem, PredefinedMenuItem};
use tauri::{AppHandle, Manager, Wry};

use crate::{MAIN, go, lock, origin, request};

pub const NEW_ID: &str = "tray-note-new";
pub const MORE_ID: &str = "tray-notes-more";
const PREFIX: &str = "note:";
const SHOWN: usize = 8;
const EVERY: Duration = Duration::from_secs(10);

#[derive(Default)]
pub struct Notes {
    sig: Mutex<Option<String>>,
}

#[derive(Debug, PartialEq)]
pub struct Note {
    id: i64,
    text: String,
    remind: Option<DateTime<Local>>,
}

pub fn parse(body: &str) -> Option<Vec<Note>> {
    let v: Value = serde_json::from_str(body).ok()?;
    Some(
        v.as_array()?
            .iter()
            .filter(|x| !x["done"].as_bool().unwrap_or(false))
            .filter_map(|x| {
                let remind = x["remind_at"]
                    .as_str()
                    .filter(|_| !x["reminded"].as_bool().unwrap_or(false))
                    .and_then(|r| DateTime::parse_from_rfc3339(r).ok())
                    .map(|t| t.with_timezone(&Local));
                Some(Note {
                    id: x["id"].as_i64()?,
                    text: x["text"].as_str()?.to_string(),
                    remind,
                })
            })
            .collect(),
    )
}

fn when(t: DateTime<Local>, now: DateTime<Local>) -> String {
    let time = t.format("%-I:%M %p");
    let day = t.date_naive();
    if day == now.date_naive() {
        time.to_string()
    } else if Some(day) == now.date_naive().succ_opt() {
        format!("tomorrow {time}")
    } else {
        format!("{} {time}", t.format("%a %-d %b"))
    }
}

pub fn label(n: &Note, now: DateTime<Local>) -> String {
    let line = n.text.lines().next().unwrap_or("");
    let mut s: String = line.chars().take(44).collect();
    if n.text.chars().count() > s.chars().count() {
        s.push('…');
    }
    if let Some(t) = n.remind {
        s.push_str("   ⏰ ");
        s.push_str(&when(t, now));
    }
    s
}

pub fn menu(app: &AppHandle, notes: &[Note]) -> tauri::Result<Menu<Wry>> {
    let now = Local::now();
    let mut items: Vec<Box<dyn IsMenuItem<Wry>>> = vec![Box::new(MenuItem::with_id(
        app,
        "tray-notes",
        "Notes",
        false,
        None::<&str>,
    )?)];
    if notes.is_empty() {
        items.push(Box::new(MenuItem::with_id(
            app,
            "tray-notes-empty",
            "Nothing to do",
            false,
            None::<&str>,
        )?));
    }
    for n in notes.iter().take(SHOWN) {
        items.push(Box::new(CheckMenuItem::with_id(
            app,
            format!("{PREFIX}{}", n.id),
            label(n, now),
            true,
            false,
            None::<&str>,
        )?));
    }
    if notes.len() > SHOWN {
        items.push(Box::new(MenuItem::with_id(
            app,
            MORE_ID,
            format!("{} more on Home…", notes.len() - SHOWN),
            true,
            None::<&str>,
        )?));
    }
    items.push(Box::new(MenuItem::with_id(
        app,
        NEW_ID,
        "New Note…",
        true,
        None::<&str>,
    )?));
    items.push(Box::new(PredefinedMenuItem::separator(app)?));
    items.push(Box::new(MenuItem::with_id(
        app,
        "tray-open",
        "Open Khinetic",
        true,
        None::<&str>,
    )?));
    items.push(Box::new(MenuItem::with_id(
        app,
        "tray-new",
        "Home",
        true,
        None::<&str>,
    )?));
    items.push(Box::new(PredefinedMenuItem::separator(app)?));
    items.push(Box::new(MenuItem::with_id(
        app,
        "tray-quit",
        "Quit Khinetic",
        true,
        None::<&str>,
    )?));
    let refs: Vec<&dyn IsMenuItem<Wry>> = items.iter().map(|b| b.as_ref()).collect();
    Menu::with_items(app, &refs)
}

fn port(app: &AppHandle) -> Option<u16> {
    origin(app)?.port()
}

fn refresh(app: &AppHandle) {
    let Some(notes) = port(app)
        .and_then(|p| request(p, "GET", "/api/sticky", None))
        .and_then(|b| parse(&b))
    else {
        return;
    };
    let now = Local::now();
    let sig = notes
        .iter()
        .map(|n| format!("{}\u{1}{}", n.id, label(n, now)))
        .collect::<Vec<_>>()
        .join("\u{2}");
    let state = app.state::<Notes>();
    {
        let mut last = lock(&state.sig);
        if last.as_deref() == Some(sig.as_str()) {
            return;
        }
        *last = Some(sig);
    }
    let a = app.clone();
    let _ = app.run_on_main_thread(move || {
        if let (Ok(m), Some(t)) = (menu(&a, &notes), a.tray_by_id("main")) {
            let _ = t.set_menu(Some(m));
        }
    });
}

pub fn spawn(app: AppHandle) {
    std::thread::spawn(move || {
        loop {
            refresh(&app);
            std::thread::sleep(EVERY);
        }
    });
}

pub fn on_menu(app: &AppHandle, id: &str) -> bool {
    if id == NEW_ID {
        go(app, "#/");
        if let Some(w) = app.get_webview_window(MAIN) {
            let _ = w.eval("setTimeout(() => { const i = document.querySelector('#padInput'); if (i) { i.scrollIntoView({ block: 'center' }); i.focus(); } }, 350)");
        }
        return true;
    }
    if id == MORE_ID {
        go(app, "#/");
        return true;
    }
    let Some(note) = id.strip_prefix(PREFIX).and_then(|n| n.parse::<i64>().ok()) else {
        return false;
    };
    let app = app.clone();
    std::thread::spawn(move || {
        if let Some(p) = port(&app) {
            let _ = request(
                p,
                "PATCH",
                &format!("/api/sticky/{note}"),
                Some(r#"{"done":true}"#),
            );
        }
        let state = app.state::<Notes>();
        *lock(&state.sig) = None;
        refresh(&app);
    });
    true
}

#[cfg(test)]
mod tests {
    use super::*;
    use chrono::TimeZone;

    #[test]
    fn reads_open_notes() {
        let body = r#"[{"id":1,"text":"done one","done":true,"remind_at":"","reminded":false},
            {"id":2,"text":"Call the vendor\nabout invoices","done":false,"remind_at":"2026-12-04T08:30:00Z","reminded":false},
            {"id":3,"text":"fired","done":false,"remind_at":"2026-12-04T01:00:00Z","reminded":true}]"#;
        let notes = parse(body).unwrap();
        assert_eq!(notes.iter().map(|n| n.id).collect::<Vec<_>>(), vec![2, 3]);
        assert!(notes[0].remind.is_some());
        assert!(notes[1].remind.is_none());
        assert!(parse("nope").is_none());
    }

    #[test]
    fn labels_are_short_with_reminder_time() {
        let now = Local.with_ymd_and_hms(2026, 12, 4, 10, 0, 0).unwrap();
        let mut n = Note {
            id: 1,
            text: "Call the vendor\nabout invoices".into(),
            remind: Some(Local.with_ymd_and_hms(2026, 12, 4, 15, 30, 0).unwrap()),
        };
        assert_eq!(label(&n, now), "Call the vendor…   ⏰ 3:30 PM");
        n.remind = Some(Local.with_ymd_and_hms(2026, 12, 5, 9, 0, 0).unwrap());
        assert_eq!(label(&n, now), "Call the vendor…   ⏰ tomorrow 9:00 AM");
        n.text = "x".repeat(60);
        n.remind = None;
        assert_eq!(label(&n, now).chars().count(), 45);
    }
}
