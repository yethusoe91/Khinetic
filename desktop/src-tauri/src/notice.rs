use std::sync::atomic::{AtomicU64, Ordering};

use block2::RcBlock;
use objc2::rc::Retained;
use objc2::runtime::{Bool, NSObject, ProtocolObject};
use objc2::{AnyThread, DefinedClass, define_class, msg_send};
use objc2_foundation::{NSBundle, NSError, NSObjectProtocol, NSString};
use objc2_user_notifications::{
    UNAuthorizationOptions, UNMutableNotificationContent, UNNotification,
    UNNotificationPresentationOptions, UNNotificationRequest, UNNotificationResponse,
    UNNotificationSound, UNUserNotificationCenter, UNUserNotificationCenterDelegate,
};
use tauri::AppHandle;

const PREFIX: &str = "khinetic";

pub struct Ivars {
    on_click: Box<dyn Fn(String) + Send + Sync>,
}

define_class!(
    #[unsafe(super(NSObject))]
    #[name = "KhineticNoticeDelegate"]
    #[ivars = Ivars]
    struct Delegate;

    unsafe impl NSObjectProtocol for Delegate {}

    unsafe impl UNUserNotificationCenterDelegate for Delegate {
        #[unsafe(method(userNotificationCenter:willPresentNotification:withCompletionHandler:))]
        fn will_present(
            &self,
            _center: &UNUserNotificationCenter,
            _notification: &UNNotification,
            handler: &block2::DynBlock<dyn Fn(UNNotificationPresentationOptions)>,
        ) {
            handler.call((UNNotificationPresentationOptions::Banner
                | UNNotificationPresentationOptions::List
                | UNNotificationPresentationOptions::Sound,));
        }

        #[unsafe(method(userNotificationCenter:didReceiveNotificationResponse:withCompletionHandler:))]
        fn did_receive(
            &self,
            _center: &UNUserNotificationCenter,
            response: &UNNotificationResponse,
            handler: &block2::DynBlock<dyn Fn()>,
        ) {
            let id = response.notification().request().identifier().to_string();
            (self.ivars().on_click)(target_of(&id));
            handler.call(());
        }
    }
);

impl Delegate {
    fn new(on_click: Box<dyn Fn(String) + Send + Sync>) -> Retained<Self> {
        let this = Self::alloc().set_ivars(Ivars { on_click });
        unsafe { msg_send![super(this), init] }
    }
}

pub fn target_of(id: &str) -> String {
    id.strip_prefix(PREFIX)
        .and_then(|rest| rest.split_once('|'))
        .map(|(_, hash)| hash)
        .filter(|h| h.starts_with("#/") && h.len() < 300)
        .unwrap_or("")
        .to_string()
}

fn identifier(n: u64, target: &str) -> String {
    let target = if target.starts_with("#/") && target.len() < 300 {
        target
    } else {
        ""
    };
    format!("{PREFIX}{n}|{target}")
}

pub fn available() -> bool {
    let in_bundle = std::env::current_exe()
        .map(|p| p.to_string_lossy().contains(".app/Contents/MacOS/"))
        .unwrap_or(false);
    in_bundle && NSBundle::mainBundle().bundleIdentifier().is_some()
}

pub fn setup(_app: &AppHandle, on_click: impl Fn(String) + Send + Sync + 'static) {
    if !available() {
        return;
    }
    let center = UNUserNotificationCenter::currentNotificationCenter();
    let delegate = Delegate::new(Box::new(on_click));
    center.setDelegate(Some(ProtocolObject::from_ref(&*delegate)));
    std::mem::forget(delegate);
    let done = RcBlock::new(|granted: Bool, err: *mut NSError| {
        log(&format!(
            "notifications allowed: {}{}",
            granted.as_bool(),
            describe(err)
        ));
    });
    center.requestAuthorizationWithOptions_completionHandler(
        UNAuthorizationOptions::Alert | UNAuthorizationOptions::Sound,
        &done,
    );
}

fn describe(err: *mut NSError) -> String {
    match unsafe { err.as_ref() } {
        Some(e) => format!(" ({})", e.localizedDescription()),
        None => String::new(),
    }
}

fn log(msg: &str) {
    use std::io::Write;
    if let Some(path) = crate::data_dir().map(|d| d.join("desktop.log"))
        && let Ok(mut f) = std::fs::OpenOptions::new().append(true).open(path)
    {
        let _ = writeln!(f, "desktop: {msg}");
    }
}

pub fn allowed() -> Option<bool> {
    if !available() {
        return None;
    }
    let (tx, rx) = std::sync::mpsc::channel();
    let done = RcBlock::new(move |granted: Bool, _err: *mut NSError| {
        let _ = tx.send(granted.as_bool());
    });
    UNUserNotificationCenter::currentNotificationCenter()
        .requestAuthorizationWithOptions_completionHandler(
            UNAuthorizationOptions::Alert | UNAuthorizationOptions::Sound,
            &done,
        );
    rx.recv_timeout(std::time::Duration::from_secs(3)).ok()
}

pub fn open_settings() {
    let mut cmd = std::process::Command::new("open");
    cmd.arg("x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=dev.khinetic.desktop");
    crate::reap(cmd);
}

static SEQ: AtomicU64 = AtomicU64::new(0);

pub fn show(title: &str, body: &str, target: &str) {
    if !available() {
        return;
    }
    let content = UNMutableNotificationContent::new();
    content.setTitle(&NSString::from_str(title));
    content.setBody(&NSString::from_str(body));
    content.setSound(Some(&UNNotificationSound::defaultSound()));
    let id = identifier(SEQ.fetch_add(1, Ordering::Relaxed), target);
    let request = UNNotificationRequest::requestWithIdentifier_content_trigger(
        &NSString::from_str(&id),
        &content,
        None,
    );
    let done = RcBlock::new(|err: *mut NSError| {
        if !err.is_null() {
            log(&format!("notification not shown{}", describe(err)));
        }
    });
    UNUserNotificationCenter::currentNotificationCenter()
        .addNotificationRequest_withCompletionHandler(&request, Some(&done));
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn click_target_round_trips() {
        assert_eq!(target_of(&identifier(3, "#/p/1/chat/5")), "#/p/1/chat/5");
        assert_eq!(target_of(&identifier(4, "")), "");
        assert_eq!(target_of(&identifier(5, "javascript:alert(1)")), "");
        assert_eq!(target_of("other|#/p/1"), "");
        assert_eq!(target_of("khinetic9|#/p/2/board/7|x"), "#/p/2/board/7|x");
    }
}
