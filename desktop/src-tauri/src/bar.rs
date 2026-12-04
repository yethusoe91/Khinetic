use std::sync::{Mutex, OnceLock};
use std::time::Duration;

use chrono::{DateTime, Local};
use serde_json::Value;
use tauri::image::Image;
use tauri::menu::{CheckMenuItem, IsMenuItem, Menu, MenuItem, PredefinedMenuItem};
use tauri::{AppHandle, Manager, Wry};

use crate::{MAIN, go, lock, origin, request};

pub const NEW_NOTE: &str = "tray-note-new";
const NOTE: &str = "note:";
const GO: &str = "go:";
const SEEN: &str = "tray-seen";
const NOTES_SHOWN: usize = 6;
const POLL: Duration = Duration::from_secs(3);
const FRAME: Duration = Duration::from_millis(110);
const FRAMES: usize = 9;
const STEP_DEG: f32 = 4.0;
const GREEN: [u8; 3] = [0x22, 0xA5, 0x5B];
const AMBER: [u8; 3] = [0xF0, 0xA0, 0x20];
const ICON: &[u8] = include_bytes!("../tray.png");

#[derive(Default)]
pub struct Bar {
    sig: Mutex<Option<String>>,
    state: Mutex<String>,
    seen: Mutex<Vec<String>>,
}

struct Icons {
    spin: Vec<Image<'static>>,
    green: Image<'static>,
    amber: Image<'static>,
}

#[derive(Debug, PartialEq)]
pub struct Note {
    id: i64,
    text: String,
    remind: Option<DateTime<Local>>,
}

#[derive(Debug, PartialEq)]
pub struct Item {
    label: String,
    href: String,
    seen: Option<String>,
}

#[derive(Debug, Default, PartialEq)]
pub struct Status {
    state: String,
    working: Vec<Item>,
    waiting: Vec<Item>,
    finished: Vec<Item>,
    notes: Vec<Note>,
}

fn short(text: &str, max: usize) -> String {
    let line = text.lines().next().unwrap_or("").trim();
    let mut s: String = line.chars().take(max).collect();
    if text.trim().chars().count() > s.chars().count() {
        s.push('…');
    }
    s
}

fn agent_name(key: &str) -> String {
    if key.len() <= 3 {
        return key.to_uppercase();
    }
    let mut c = key.chars();
    c.next()
        .map(|f| f.to_uppercase().chain(c).collect())
        .unwrap_or_default()
}

fn minutes(secs: i64) -> String {
    match secs {
        s if s < 60 => "just started".into(),
        s if s < 3600 => format!("{}m", s / 60),
        s => format!("{}h {}m", s / 3600, s % 3600 / 60),
    }
}

fn href(x: &Value) -> Option<String> {
    let pid = x["project_id"].as_i64()?;
    Some(match (x["session_id"].as_i64(), x["card_id"].as_i64()) {
        (Some(sid), _) => format!("#/p/{pid}/chat/{sid}"),
        _ => format!("#/p/{pid}/board"),
    })
}

fn seen_path(x: &Value) -> Option<String> {
    match (x["card_id"].as_i64(), x["session_id"].as_i64()) {
        (Some(c), _) => Some(format!("/api/cards/{c}/seen")),
        (None, Some(s)) => Some(format!("/api/sessions/{s}/seen")),
        _ => None,
    }
}

fn where_(x: &Value) -> String {
    let title = short(x["title"].as_str().unwrap_or(""), 38);
    let project = short(x["project"].as_str().unwrap_or(""), 18);
    match x["card_id"].as_i64() {
        Some(c) => format!("#{c} {title} · {project}"),
        None => format!("{title} · {project}"),
    }
}

fn list(v: &Value) -> &[Value] {
    v.as_array().map(|a| a.as_slice()).unwrap_or(&[])
}

fn parse_notes(v: &Value) -> Vec<Note> {
    list(v)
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
        .collect()
}

pub fn parse(body: &str) -> Option<Status> {
    let v: Value = serde_json::from_str(body).ok()?;
    let state = v["state"].as_str()?.to_string();
    let working = list(&v["working"])
        .iter()
        .filter_map(|x| {
            let who = agent_name(x["agent"].as_str().unwrap_or(""));
            let mut label = format!("{who} · {}", where_(x));
            let doing = short(x["activity"].as_str().unwrap_or(""), 30);
            if !doing.is_empty() {
                label.push_str(&format!(" — {doing}"));
            }
            label.push_str(&format!(" · {}", minutes(x["seconds"].as_i64().unwrap_or(0))));
            Some(Item { label, href: href(x)?, seen: None })
        })
        .collect();
    let mut waiting: Vec<Item> = list(&v["review"])
        .iter()
        .filter_map(|x| {
            Some(Item {
                label: format!("Review {}", where_(x)),
                href: format!("#/p/{}/board", x["project_id"].as_i64()?),
                seen: None,
            })
        })
        .collect();
    waiting.extend(list(&v["failed"]).iter().filter_map(|x| {
        Some(Item {
            label: format!("Failed: {}", where_(x)),
            href: href(x)?,
            seen: seen_path(x),
        })
    }));
    let finished = list(&v["finished"])
        .iter()
        .filter_map(|x| {
            let who = agent_name(x["agent"].as_str().unwrap_or(""));
            Some(Item {
                label: format!("{who} · {}", where_(x)),
                href: href(x)?,
                seen: seen_path(x),
            })
        })
        .collect();
    Some(Status {
        state,
        working,
        waiting,
        finished,
        notes: parse_notes(&v["notes"]),
    })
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
    let mut s = short(&n.text, 44);
    if let Some(t) = n.remind {
        s.push_str("   ⏰ ");
        s.push_str(&when(t, now));
    }
    s
}

pub fn tooltip(st: &Status) -> String {
    let n = |v: &Vec<Item>| v.len();
    match st.state.as_str() {
        "working" => format!("Khinetic · {} working", n(&st.working)),
        "waiting" => format!("Khinetic · {} need you", n(&st.waiting)),
        "done" => format!("Khinetic · {} finished", n(&st.finished)),
        _ => "Khinetic".into(),
    }
}

type Items = Vec<Box<dyn IsMenuItem<Wry>>>;

fn header(app: &AppHandle, items: &mut Items, text: String) -> tauri::Result<()> {
    if !items.is_empty() {
        items.push(Box::new(PredefinedMenuItem::separator(app)?));
    }
    items.push(Box::new(MenuItem::new(app, text, false, None::<&str>)?));
    Ok(())
}

fn links(app: &AppHandle, items: &mut Items, xs: &[Item]) -> tauri::Result<()> {
    for x in xs {
        items.push(Box::new(MenuItem::with_id(
            app,
            format!("{GO}{}", x.href),
            &x.label,
            true,
            None::<&str>,
        )?));
    }
    Ok(())
}

fn plain(app: &AppHandle, id: &str, text: &str) -> tauri::Result<Box<dyn IsMenuItem<Wry>>> {
    Ok(Box::new(MenuItem::with_id(app, id, text, true, None::<&str>)?))
}

pub fn menu(app: &AppHandle, st: &Status) -> tauri::Result<Menu<Wry>> {
    let now = Local::now();
    let mut items: Items = vec![];
    if !st.working.is_empty() {
        header(app, &mut items, format!("Working now ({})", st.working.len()))?;
        links(app, &mut items, &st.working)?;
    }
    if !st.waiting.is_empty() {
        header(app, &mut items, format!("Needs you ({})", st.waiting.len()))?;
        links(app, &mut items, &st.waiting)?;
    }
    if !st.finished.is_empty() {
        header(app, &mut items, format!("Finished ({})", st.finished.len()))?;
        links(app, &mut items, &st.finished)?;
        items.push(plain(app, SEEN, "Mark All as Seen")?);
    }
    if items.is_empty() {
        items.push(Box::new(MenuItem::new(app, "All quiet", false, None::<&str>)?));
    }
    header(app, &mut items, "Notes".into())?;
    for n in st.notes.iter().take(NOTES_SHOWN) {
        items.push(Box::new(CheckMenuItem::with_id(
            app,
            format!("{NOTE}{}", n.id),
            label(n, now),
            true,
            false,
            None::<&str>,
        )?));
    }
    if st.notes.len() > NOTES_SHOWN {
        items.push(Box::new(MenuItem::with_id(
            app,
            format!("{GO}#/"),
            format!("{} more on Home…", st.notes.len() - NOTES_SHOWN),
            true,
            None::<&str>,
        )?));
    }
    items.push(plain(app, NEW_NOTE, "New Note…")?);
    items.push(Box::new(PredefinedMenuItem::separator(app)?));
    items.push(plain(app, "tray-open", "Open Khinetic")?);
    items.push(plain(app, &format!("{GO}#/"), "Home")?);
    items.push(plain(app, &format!("{GO}#/floor"), "Garden")?);
    items.push(plain(app, &format!("{GO}#/summary"), "Today's Summary")?);
    items.push(Box::new(PredefinedMenuItem::separator(app)?));
    items.push(plain(app, "tray-quit", "Quit Khinetic")?);
    let refs: Vec<&dyn IsMenuItem<Wry>> = items.iter().map(|b| b.as_ref()).collect();
    Menu::with_items(app, &refs)
}

fn rotate(src: &[u8], w: usize, h: usize, deg: f32) -> Vec<u8> {
    let (sin, cos) = deg.to_radians().sin_cos();
    let (cx, cy) = ((w as f32 - 1.0) / 2.0, (h as f32 - 1.0) / 2.0);
    let alpha = |x: i64, y: i64| -> f32 {
        if x < 0 || y < 0 || x >= w as i64 || y >= h as i64 {
            0.0
        } else {
            src[(y as usize * w + x as usize) * 4 + 3] as f32
        }
    };
    let mut out = vec![0u8; w * h * 4];
    for y in 0..h {
        for x in 0..w {
            let (dx, dy) = (x as f32 - cx, y as f32 - cy);
            let sx = cos * dx + sin * dy + cx;
            let sy = -sin * dx + cos * dy + cy;
            let (x0, y0) = (sx.floor(), sy.floor());
            let (fx, fy) = (sx - x0, sy - y0);
            let (x0, y0) = (x0 as i64, y0 as i64);
            let a = alpha(x0, y0) * (1.0 - fx) * (1.0 - fy)
                + alpha(x0 + 1, y0) * fx * (1.0 - fy)
                + alpha(x0, y0 + 1) * (1.0 - fx) * fy
                + alpha(x0 + 1, y0 + 1) * fx * fy;
            out[(y * w + x) * 4 + 3] = a.round().clamp(0.0, 255.0) as u8;
        }
    }
    out
}

fn tint(src: &[u8], rgb: [u8; 3]) -> Vec<u8> {
    src.chunks(4)
        .flat_map(|p| [rgb[0], rgb[1], rgb[2], p[3]])
        .collect()
}

fn icons() -> Option<&'static Icons> {
    static ICONS: OnceLock<Option<Icons>> = OnceLock::new();
    ICONS
        .get_or_init(|| {
            let base = Image::from_bytes(ICON).ok()?;
            let (w, h) = (base.width(), base.height());
            let px = base.rgba().to_vec();
            let spin = (0..FRAMES)
                .map(|i| {
                    let f = rotate(&px, w as usize, h as usize, i as f32 * STEP_DEG);
                    Image::new_owned(f, w, h)
                })
                .collect();
            Some(Icons {
                spin,
                green: Image::new_owned(tint(&px, GREEN), w, h),
                amber: Image::new_owned(tint(&px, AMBER), w, h),
            })
        })
        .as_ref()
}

fn port(app: &AppHandle) -> Option<u16> {
    origin(app)?.port()
}

fn set_state(app: &AppHandle, state: &str) {
    {
        let bar = app.state::<Bar>();
        let mut cur = lock(&bar.state);
        if *cur == state {
            return;
        }
        *cur = state.to_string();
    }
    let Some(ic) = icons() else { return };
    let (img, template) = match state {
        "done" => (ic.green.clone(), false),
        "waiting" => (ic.amber.clone(), false),
        _ => (ic.spin[0].clone(), true),
    };
    let a = app.clone();
    let _ = app.run_on_main_thread(move || {
        if let Some(t) = a.tray_by_id("main") {
            let _ = t.set_icon_with_as_template(Some(img), template);
        }
    });
}

fn refresh(app: &AppHandle) {
    let Some(st) = port(app)
        .and_then(|p| request(p, "GET", "/api/status", None))
        .and_then(|b| parse(&b))
    else {
        return;
    };
    set_state(app, &st.state);
    *lock(&app.state::<Bar>().seen) = st
        .finished
        .iter()
        .chain(st.waiting.iter())
        .filter_map(|x| x.seen.clone())
        .collect();
    let now = Local::now();
    let sig = [&st.working, &st.waiting, &st.finished]
        .iter()
        .flat_map(|xs| xs.iter().map(|x| x.label.clone()))
        .chain(st.notes.iter().map(|n| format!("{}\u{1}{}", n.id, label(n, now))))
        .collect::<Vec<_>>()
        .join("\u{2}");
    let tip = tooltip(&st);
    let count = (st.state == "working" && st.working.len() > 1).then(|| st.working.len().to_string());
    {
        let bar = app.state::<Bar>();
        let mut last = lock(&bar.sig);
        if last.as_deref() == Some(sig.as_str()) {
            return;
        }
        *last = Some(sig);
    }
    let a = app.clone();
    let _ = app.run_on_main_thread(move || {
        if let (Ok(m), Some(t)) = (menu(&a, &st), a.tray_by_id("main")) {
            let _ = t.set_menu(Some(m));
            let _ = t.set_tooltip(Some(tip));
            let _ = t.set_title(count);
        }
    });
}

fn animate(app: AppHandle) {
    let mut i = 0;
    loop {
        let working = *lock(&app.state::<Bar>().state) == "working";
        let Some(ic) = icons().filter(|_| working) else {
            i = 0;
            std::thread::sleep(Duration::from_millis(400));
            continue;
        };
        i = (i + 1) % ic.spin.len();
        let img = ic.spin[i].clone();
        let a = app.clone();
        let _ = app.run_on_main_thread(move || {
            let still = *lock(&a.state::<Bar>().state) == "working";
            if let Some(t) = a.tray_by_id("main").filter(|_| still) {
                let _ = t.set_icon_with_as_template(Some(img), true);
            }
        });
        std::thread::sleep(FRAME);
    }
}

pub fn spawn(app: AppHandle) {
    let a = app.clone();
    std::thread::spawn(move || animate(a));
    std::thread::spawn(move || {
        loop {
            refresh(&app);
            std::thread::sleep(POLL);
        }
    });
}

fn after(app: &AppHandle, f: impl FnOnce(u16) + Send + 'static) {
    let app = app.clone();
    std::thread::spawn(move || {
        if let Some(p) = port(&app) {
            f(p);
        }
        *lock(&app.state::<Bar>().sig) = None;
        refresh(&app);
    });
}

pub fn on_menu(app: &AppHandle, id: &str) -> bool {
    if id == NEW_NOTE {
        go(app, "#/");
        if let Some(w) = app.get_webview_window(MAIN) {
            let _ = w.eval("setTimeout(() => { const i = document.querySelector('#padInput'); if (i) { i.scrollIntoView({ block: 'center' }); i.focus(); } }, 350)");
        }
        return true;
    }
    if let Some(hash) = id.strip_prefix(GO).filter(|h| h.starts_with("#/")) {
        go(app, hash);
        return true;
    }
    if id == SEEN {
        let paths = lock(&app.state::<Bar>().seen).clone();
        after(app, move |p| {
            for path in paths {
                let _ = request(p, "POST", &path, None);
            }
        });
        return true;
    }
    let Some(note) = id.strip_prefix(NOTE).and_then(|n| n.parse::<i64>().ok()) else {
        return false;
    };
    after(app, move |p| {
        let _ = request(p, "PATCH", &format!("/api/sticky/{note}"), Some(r#"{"done":true}"#));
    });
    true
}

#[cfg(test)]
mod tests {
    use super::*;
    use chrono::TimeZone;

    const BODY: &str = r#"{"state":"working",
        "working":[{"session_id":4,"card_id":null,"project_id":1,"project":"Shop","title":"plan the launch","agent":"pm","activity":"Reading files","seconds":125}],
        "review":[{"card_id":9,"project_id":1,"project":"Shop","title":"check the site"}],
        "failed":[{"session_id":7,"card_id":3,"project_id":2,"project":"Blog","title":"deploy","agent":"dev"}],
        "finished":[{"session_id":5,"card_id":null,"project_id":1,"project":"Shop","title":"notes","agent":"lead"}],
        "notes":[{"id":1,"text":"done one","done":true,"remind_at":"","reminded":false},
            {"id":2,"text":"Call the vendor\nabout invoices","done":false,"remind_at":"2026-12-04T08:30:00Z","reminded":false},
            {"id":3,"text":"fired","done":false,"remind_at":"2026-12-04T01:00:00Z","reminded":true}]}"#;

    #[test]
    fn reads_status() {
        let st = parse(BODY).unwrap();
        assert_eq!(st.state, "working");
        assert_eq!(st.working[0].label, "PM · plan the launch · Shop — Reading files · 2m");
        assert_eq!(st.working[0].href, "#/p/1/chat/4");
        assert_eq!(st.waiting[0].label, "Review #9 check the site · Shop");
        assert_eq!(st.waiting[0].href, "#/p/1/board");
        assert_eq!(st.waiting[1].label, "Failed: #3 deploy · Blog");
        assert_eq!(st.waiting[1].seen.as_deref(), Some("/api/cards/3/seen"));
        assert_eq!(st.finished[0].label, "Lead · notes · Shop");
        assert_eq!(st.finished[0].seen.as_deref(), Some("/api/sessions/5/seen"));
        assert_eq!(st.notes.iter().map(|n| n.id).collect::<Vec<_>>(), vec![2, 3]);
        assert!(st.notes[0].remind.is_some() && st.notes[1].remind.is_none());
        assert_eq!(tooltip(&st), "Khinetic · 1 working");
        assert!(parse("nope").is_none());
        assert!(parse(r#"{"state":"idle"}"#).unwrap().working.is_empty());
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

    #[test]
    fn spin_frames_keep_the_shape() {
        let base = Image::from_bytes(ICON).unwrap();
        let (w, h) = (base.width() as usize, base.height() as usize);
        let px = base.rgba();
        let ink = |b: &[u8]| b.chunks(4).map(|p| p[3] as u64).sum::<u64>();
        let same = rotate(px, w, h, 0.0);
        assert_eq!(ink(&same), ink(px));
        let turned = rotate(px, w, h, 36.0);
        let diff = ink(&turned) as f64 / ink(px) as f64;
        assert!((0.95..1.05).contains(&diff), "{diff}");
        assert!(tint(px, GREEN).chunks(4).all(|p| p[3] == 0 || p[..3] == GREEN));
        assert_eq!(minutes(30), "just started");
        assert_eq!(minutes(3720), "1h 2m");
        assert_eq!(agent_name("qa"), "QA");
        assert_eq!(agent_name("lead"), "Lead");
    }
}
