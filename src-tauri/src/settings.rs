use serde::{Deserialize, Serialize};
use std::{io::Write, path::PathBuf, sync::Mutex};
use tauri::{AppHandle, Manager, State};
use tauri_plugin_global_shortcut::{GlobalShortcutExt, Shortcut};

use crate::{
    startup,
    translation::{translation_endpoint, TranslationProvider},
    updates::UpdateState,
};

#[derive(Clone, Default, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
enum PanelTheme {
    Mint,
    Blue,
    Warm,
    #[default]
    #[serde(other)]
    Dark,
}

#[derive(Clone, Deserialize, Serialize)]
#[serde(default, rename_all = "camelCase")]
pub struct Preferences {
    pub launch_at_login: bool,
    pub automatic_updates: bool,
    panel_theme: PanelTheme,
    pub panel_transparency: u8,
    pub panel_shortcut: String,
    pub pin_shortcut: String,
    pub capture_shortcut: String,
    pub translation_provider: Option<TranslationProvider>,
    pub my_memory_email: String,
    pub translation_url: String,
    pub translation_model: String,
    pub translation_target: String,
}

impl Default for Preferences {
    fn default() -> Self {
        Self {
            launch_at_login: true,
            automatic_updates: false,
            panel_theme: PanelTheme::default(),
            panel_transparency: 24,
            panel_shortcut: "Alt+X".into(),
            pin_shortcut: "F3".into(),
            capture_shortcut: "Ctrl+Shift+A".into(),
            translation_provider: None,
            my_memory_email: String::new(),
            translation_url: "https://api.openai.com/v1".into(),
            translation_model: String::new(),
            translation_target: "自动（中英互译）".into(),
        }
    }
}

pub struct SettingsState {
    path: PathBuf,
    data: Mutex<Snapshot>,
}

#[derive(Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Snapshot {
    settings: Preferences,
    shortcut_error: Option<String>,
    startup_error: Option<String>,
    #[serde(skip)]
    registered: [Option<u32>; 3],
}

fn parse_shortcut(text: &str) -> Result<Shortcut, String> {
    let shortcut = text
        .parse::<Shortcut>()
        .map_err(|_| format!("无法识别快捷键 {text}。"))?;
    if shortcut.mods.is_empty()
        && !text.strip_prefix('F').is_some_and(|key| {
            key.parse::<u8>()
                .is_ok_and(|number| (1..=24).contains(&number))
        })
    {
        return Err("请使用 Ctrl、Alt、Shift、Win 组合键或 F1–F24。".into());
    }
    Ok(shortcut)
}

impl SettingsState {
    pub fn load(app: &AppHandle) -> Result<Self, String> {
        let path = app
            .path()
            .app_config_dir()
            .map_err(|error| error.to_string())?
            .join("settings.json");
        let mut settings: Preferences = match std::fs::read(&path) {
            Ok(bytes) => serde_json::from_slice(&bytes).unwrap_or_default(),
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => Preferences::default(),
            Err(error) => return Err(format!("无法读取设置：{error}")),
        };
        settings.panel_transparency = settings.panel_transparency.min(55);
        settings.translation_provider = Some(settings.provider());
        let startup_error = startup::set_enabled(app, settings.launch_at_login).err();
        let mut registered = [None; 3];
        let mut errors = Vec::new();
        for (index, text) in settings.shortcuts().into_iter().enumerate() {
            match parse_shortcut(text).and_then(|key| {
                if registered.contains(&Some(key.id())) {
                    return Err(format!("快捷键 {text} 重复。"));
                }
                app.global_shortcut()
                    .register(key)
                    .map_err(|_| format!("无法注册 {text}，可能已被占用。"))?;
                Ok(key.id())
            }) {
                Ok(id) => registered[index] = Some(id),
                Err(error) => errors.push(error),
            }
        }
        Ok(Self {
            path,
            data: Mutex::new(Snapshot {
                settings,
                shortcut_error: (!errors.is_empty()).then(|| errors.join(" ")),
                startup_error,
                registered,
            }),
        })
    }

    pub fn preferences(&self) -> Result<Preferences, String> {
        self.data
            .lock()
            .map(|data| data.settings.clone())
            .map_err(|e| e.to_string())
    }

    pub fn action(&self, id: u32) -> Option<usize> {
        self.data
            .try_lock()
            .ok()?
            .registered
            .iter()
            .position(|registered| *registered == Some(id))
    }

    fn persist(&self, settings: &Preferences) -> Result<(), String> {
        let dir = self.path.parent().unwrap();
        std::fs::create_dir_all(dir).map_err(|e| format!("无法创建设置目录：{e}"))?;
        let mut file = tempfile::NamedTempFile::new_in(dir).map_err(|e| e.to_string())?;
        let bytes = serde_json::to_vec_pretty(settings).map_err(|e| e.to_string())?;
        file.write_all(&bytes).map_err(|e| e.to_string())?;
        file.persist(&self.path)
            .map_err(|e| format!("无法保存设置：{e}"))?;
        Ok(())
    }
}

#[tauri::command]
pub fn get_settings(state: State<'_, SettingsState>) -> Result<Snapshot, String> {
    state
        .data
        .lock()
        .map(|data| data.clone())
        .map_err(|e| e.to_string())
}

#[tauri::command]
pub fn save_settings(
    app: AppHandle,
    state: State<'_, SettingsState>,
    mut settings: Preferences,
) -> Result<Snapshot, String> {
    settings.panel_transparency = settings.panel_transparency.min(55);
    settings.translation_provider = Some(settings.provider());
    settings.my_memory_email = settings.my_memory_email.trim().to_owned();
    let mut data = state.data.lock().map_err(|e| e.to_string())?;
    let [panel, pin, capture] = settings.shortcuts().map(parse_shortcut);
    let proposed = [panel?, pin?, capture?];
    let ids = proposed.map(|key| Some(key.id()));
    if ids[0] == ids[1] || ids[0] == ids[2] || ids[1] == ids[2] {
        return Err("面板、贴图和截图需要使用不同的快捷键。".into());
    }
    if settings.provider() == TranslationProvider::Custom {
        translation_endpoint(&settings.translation_url)?;
    }

    let global = app.global_shortcut();
    let mut added = Vec::new();
    for key in proposed {
        if !data.registered.contains(&Some(key.id())) {
            if let Err(error) = global.register(key) {
                for added_key in added {
                    let _ = global.unregister(added_key);
                }
                return Err(format!("无法注册 {key}，可能已被占用。{error}"));
            }
            added.push(key);
        }
    }
    let startup_changed = settings.launch_at_login != data.settings.launch_at_login;
    let sync_startup = startup_changed || data.startup_error.is_some();
    let result = (|| {
        if sync_startup {
            startup::set_enabled(&app, settings.launch_at_login)?;
        }
        if let Err(error) = state.persist(&settings) {
            if startup_changed {
                if let Err(rollback) = startup::set_enabled(&app, data.settings.launch_at_login) {
                    data.startup_error = Some(rollback.clone());
                    return Err(format!("{error} 未能还原开机启动设置：{rollback}"));
                }
            }
            return Err(error);
        }
        Ok(())
    })();
    if let Err(error) = result {
        for key in added {
            let _ = global.unregister(key);
        }
        return Err(error);
    }
    let old_texts = data.settings.shortcuts();
    for (index, old_id) in data.registered.iter().enumerate() {
        if old_id.is_some() && !ids.contains(old_id) {
            if let Ok(old_key) = parse_shortcut(old_texts[index]) {
                let _ = global.unregister(old_key);
            }
        }
    }
    *data = Snapshot {
        settings,
        registered: ids,
        shortcut_error: None,
        startup_error: None,
    };
    app.state::<UpdateState>()
        .set_automatic(data.settings.automatic_updates);
    Ok(data.clone())
}

impl Preferences {
    fn shortcuts(&self) -> [&str; 3] {
        [
            &self.panel_shortcut,
            &self.pin_shortcut,
            &self.capture_shortcut,
        ]
    }

    pub fn provider(&self) -> TranslationProvider {
        self.translation_provider.unwrap_or_else(|| {
            if self.translation_model.trim().is_empty() {
                TranslationProvider::Free
            } else {
                TranslationProvider::Custom
            }
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn enables_startup_for_existing_settings_and_keeps_explicit_opt_out() {
        let existing: Preferences = serde_json::from_str(r#"{"panelShortcut":"Alt+K"}"#).unwrap();
        assert!(existing.launch_at_login);
        assert_eq!(existing.panel_shortcut, "Alt+K");
        assert_eq!(existing.panel_transparency, 24);
        assert!(matches!(existing.panel_theme, PanelTheme::Dark));

        let disabled: Preferences = serde_json::from_str(r#"{"launchAtLogin":false}"#).unwrap();
        let saved = serde_json::to_string(&disabled).unwrap();
        assert!(
            !serde_json::from_str::<Preferences>(&saved)
                .unwrap()
                .launch_at_login
        );
    }

    #[test]
    fn automatic_updates_are_opt_in_and_persist() {
        let existing: Preferences = serde_json::from_str(r#"{"panelShortcut":"Alt+K"}"#).unwrap();
        assert!(!existing.automatic_updates);
        let enabled = Preferences {
            automatic_updates: true,
            ..existing
        };
        let saved = serde_json::to_string(&enabled).unwrap();
        assert!(
            serde_json::from_str::<Preferences>(&saved)
                .unwrap()
                .automatic_updates
        );
    }

    #[test]
    fn panel_appearance_round_trips_and_unknown_theme_uses_default() {
        let preferences: Preferences =
            serde_json::from_str(r#"{"panelTheme":"blue","panelTransparency":40}"#).unwrap();
        let saved = serde_json::to_string(&preferences).unwrap();
        let restored: Preferences = serde_json::from_str(&saved).unwrap();
        assert!(matches!(restored.panel_theme, PanelTheme::Blue));
        assert_eq!(restored.panel_transparency, 40);
        let unknown: Preferences = serde_json::from_str(r#"{"panelTheme":"future"}"#).unwrap();
        assert!(matches!(unknown.panel_theme, PanelTheme::Dark));
    }
}
