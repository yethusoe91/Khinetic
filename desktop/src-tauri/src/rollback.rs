use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};

use serde_json::{Value, json};

const FOLDER: &str = "app-update";
const PREVIOUS: &str = "previous-app";
const TRIAL: &str = "trial.json";
const FAILED: &str = "failed.json";
const STAMP: &str = "%Y-%m-%dT%H%M%SZ";

#[derive(Clone, Debug, PartialEq)]
pub struct Attempt {
    pub version: String,
    pub from: String,
    pub at: String,
    pub told: bool,
    pub restored: bool,
}

impl Attempt {
    fn read(file: &Path) -> Option<Self> {
        let v: Value = serde_json::from_str(&std::fs::read_to_string(file).ok()?).ok()?;
        let text = |k: &str| v[k].as_str().map(str::to_string);
        Some(Self {
            version: text("version")?,
            from: text("from")?,
            at: text("at")?,
            told: v["told"] == true,
            restored: v["restored"] == true,
        })
    }

    fn write(&self, file: &Path) -> Result<(), String> {
        let body = json!({"version": self.version, "from": self.from, "at": self.at, "told": self.told, "restored": self.restored});
        let part = file.with_extension("part");
        std::fs::write(&part, body.to_string())
            .and_then(|()| std::fs::rename(&part, file))
            .map_err(|e| format!("write {}: {e}", file.display()))
    }
}

fn path(data: &Path, name: &str) -> PathBuf {
    data.join(FOLDER).join(name)
}

pub fn bundle() -> Option<PathBuf> {
    let exe = std::env::current_exe().ok()?;
    bundle_of(&exe)
}

fn bundle_of(exe: &Path) -> Option<PathBuf> {
    let app = exe.parent()?.parent()?.parent()?;
    (app.extension()? == "app").then(|| app.to_path_buf())
}

fn remove(p: &Path) -> Result<(), String> {
    match std::fs::symlink_metadata(p) {
        Err(_) => return Ok(()),
        Ok(m) if m.is_dir() => std::fs::remove_dir_all(p),
        Ok(_) => std::fs::remove_file(p),
    }
    .map_err(|e| format!("remove {}: {e}", p.display()))
}

fn run(cmd: &mut Command) -> Result<(), String> {
    let out = cmd
        .stdin(Stdio::null())
        .output()
        .map_err(|e| e.to_string())?;
    if out.status.success() {
        return Ok(());
    }
    Err(String::from_utf8_lossy(&out.stderr).trim().to_string())
}

fn copy_app(from: &Path, to: &Path) -> Result<(), String> {
    remove(to)?;
    run(Command::new("/usr/bin/ditto").arg(from).arg(to))?;
    run(Command::new("/usr/bin/codesign")
        .args(["--verify", "--deep", "--strict"])
        .arg(to))
}

pub fn keep(app: &Path, data: &Path, from: &str, version: &str) -> Result<(), String> {
    std::fs::create_dir_all(data.join(FOLDER)).map_err(|e| e.to_string())?;
    remove(&path(data, TRIAL))?;
    let (part, kept) = (path(data, "previous-app.part"), path(data, PREVIOUS));
    copy_app(app, &part)?;
    remove(&kept)?;
    std::fs::rename(&part, &kept).map_err(|e| e.to_string())?;
    Attempt {
        version: version.into(),
        from: from.into(),
        at: chrono::Utc::now().format(STAMP).to_string(),
        told: false,
        restored: false,
    }
    .write(&path(data, TRIAL))
}

pub fn cancel(data: &Path) {
    let _ = remove(&path(data, TRIAL));
}

pub fn trial(data: &Path, running: &str) -> Option<Attempt> {
    Attempt::read(&path(data, TRIAL)).filter(|t| t.version == running)
}

pub fn failed(data: &Path) -> Option<Attempt> {
    Attempt::read(&path(data, FAILED))
}

pub fn put_back(app: &Path, data: &Path, trial: &Attempt) -> Result<(), String> {
    let kept = path(data, PREVIOUS);
    if !kept.is_dir() {
        return Err("the saved copy is missing".into());
    }
    let folder = app.parent().ok_or("the app has no folder")?;
    let (staged, broken) = (
        folder.join(".Khinetic-previous"),
        folder.join(".Khinetic-failed"),
    );
    if let Err(e) = copy_app(&kept, &staged) {
        let _ = remove(&staged);
        return Err(e);
    }
    remove(&broken)?;
    std::fs::rename(app, &broken).map_err(|e| e.to_string())?;
    if let Err(e) = std::fs::rename(&staged, app) {
        let _ = std::fs::rename(&broken, app);
        let _ = remove(&staged);
        return Err(e.to_string());
    }
    let _ = trial.write(&path(data, FAILED));
    cancel(data);
    let _ = remove(&broken);
    Ok(())
}

pub fn started(data: &Path, running: &str) -> Option<Attempt> {
    cancel(data);
    let f = failed(data)?;
    if f.version == running {
        let _ = remove(&path(data, FAILED));
        return None;
    }
    if f.told {
        return None;
    }
    let _ = Attempt {
        told: true,
        ..f.clone()
    }
    .write(&path(data, FAILED));
    Some(f)
}

pub fn backup_before(data: &Path, attempt: &Attempt) -> Option<String> {
    std::fs::read_dir(data.join("backups"))
        .ok()?
        .flatten()
        .filter_map(|e| e.file_name().into_string().ok())
        .filter(|n| {
            n.strip_prefix("khinetic-")
                .and_then(|n| n.strip_suffix("-upgrade.db"))
                .is_some_and(|at| at >= attempt.at.as_str())
        })
        .min()
}

pub fn restore_on_start(data: &Path, attempt: &Attempt, backup: &str) -> Result<(), String> {
    let link = data.join("khinetic.db.restore");
    remove(&link)?;
    Attempt {
        restored: true,
        ..attempt.clone()
    }
    .write(&path(data, FAILED))?;
    std::os::unix::fs::symlink(data.join("backups").join(backup), &link).map_err(|e| e.to_string())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn scratch(name: &str) -> PathBuf {
        let d = std::env::temp_dir().join(format!("khinetic-{name}-{}", std::process::id()));
        let _ = remove(&d);
        std::fs::create_dir_all(&d).unwrap();
        d
    }

    fn fake_app(at: &Path, mark: &str) {
        let macos = at.join("Contents/MacOS");
        std::fs::create_dir_all(&macos).unwrap();
        std::fs::create_dir_all(at.join("Contents/Resources")).unwrap();
        std::fs::copy("/bin/echo", macos.join("fake")).unwrap();
        std::fs::write(at.join("Contents/Info.plist"), "<?xml version=\"1.0\"?><plist version=\"1.0\"><dict><key>CFBundleExecutable</key><string>fake</string><key>CFBundleIdentifier</key><string>test.fake</string></dict></plist>").unwrap();
        std::fs::write(at.join("Contents/Resources/mark"), mark).unwrap();
        run(Command::new("/usr/bin/codesign")
            .args(["--force", "-s", "-"])
            .arg(at))
        .unwrap();
    }

    fn mark(app: &Path) -> String {
        std::fs::read_to_string(app.join("Contents/Resources/mark")).unwrap()
    }

    #[test]
    fn failed_update_puts_the_old_app_back_and_is_told_once() {
        let d = scratch("swap");
        let (app, data) = (d.join("Khinetic.app"), d.join("data"));
        fake_app(&app, "old");
        keep(&app, &data, "1.0.0", "1.1.0").unwrap();
        assert_eq!(trial(&data, "1.0.0"), None);
        remove(&app).unwrap();
        fake_app(&app, "new");
        let t = trial(&data, "1.1.0").unwrap();
        put_back(&app, &data, &t).unwrap();
        assert_eq!(mark(&app), "old");
        assert_eq!(trial(&data, "1.1.0"), None);
        assert_eq!(failed(&data).unwrap().version, "1.1.0");
        let left: Vec<_> = std::fs::read_dir(&d).unwrap().flatten().map(|e| e.file_name()).collect();
        assert_eq!(left.len(), 2, "{left:?}");
        assert_eq!(started(&data, "1.0.0").unwrap().from, "1.0.0");
        assert_eq!(started(&data, "1.0.0"), None);
        assert!(failed(&data).is_some());
        assert_eq!(started(&data, "1.1.0"), None);
        assert_eq!(failed(&data), None);
        remove(&d).unwrap();
    }

    #[test]
    fn damaged_copy_never_replaces_the_app() {
        let d = scratch("damaged");
        let (app, data) = (d.join("Khinetic.app"), d.join("data"));
        fake_app(&app, "old");
        keep(&app, &data, "1.0.0", "1.1.0").unwrap();
        std::fs::write(path(&data, PREVIOUS).join("Contents/Resources/mark"), "changed").unwrap();
        remove(&app).unwrap();
        fake_app(&app, "new");
        let t = trial(&data, "1.1.0").unwrap();
        assert!(put_back(&app, &data, &t).is_err());
        assert_eq!(mark(&app), "new");
        assert!(!d.join(".Khinetic-previous").exists());
        remove(&path(&data, PREVIOUS)).unwrap();
        assert!(put_back(&app, &data, &t).is_err());
        assert_eq!(mark(&app), "new");
        remove(&d).unwrap();
    }

    #[test]
    fn good_update_ends_the_trial() {
        let d = scratch("good");
        let app = d.join("Khinetic.app");
        fake_app(&app, "old");
        keep(&app, &d, "1.0.0", "1.1.0").unwrap();
        assert_eq!(started(&d, "1.1.0"), None);
        assert_eq!(trial(&d, "1.1.0"), None);
        remove(&d).unwrap();
    }

    #[test]
    fn restores_the_first_copy_made_by_the_failed_version() {
        let d = scratch("backup");
        std::fs::create_dir_all(d.join("backups")).unwrap();
        std::fs::create_dir_all(d.join(FOLDER)).unwrap();
        let a = Attempt { version: "1.1.0".into(), from: "1.0.0".into(), at: "2026-01-02T100000Z".into(), told: false, restored: false };
        assert_eq!(backup_before(&d, &a), None);
        for n in ["01T100000Z-upgrade", "02T100500Z-upgrade", "02T100900Z-upgrade", "02T100100Z-auto"] {
            std::fs::write(d.join(format!("backups/khinetic-2026-01-{n}.db")), "x").unwrap();
        }
        let b = backup_before(&d, &a).unwrap();
        assert_eq!(b, "khinetic-2026-01-02T100500Z-upgrade.db");
        restore_on_start(&d, &a, &b).unwrap();
        assert_eq!(std::fs::read_link(d.join("khinetic.db.restore")).unwrap(), d.join("backups").join(&b));
        assert!(failed(&d).unwrap().restored);
        remove(&d).unwrap();
    }

    #[test]
    fn finds_the_app_around_the_program() {
        assert_eq!(bundle_of(Path::new("/Applications/Khinetic.app/Contents/MacOS/x")), Some("/Applications/Khinetic.app".into()));
        assert_eq!(bundle_of(Path::new("/src/target/debug/x")), None);
    }
}
