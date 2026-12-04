use std::path::{Component, Path, PathBuf, Prefix};
use windows::{
    core::{w, GUID, PCWSTR},
    Win32::{
        System::Registry::{RegGetValueW, HKEY_CURRENT_USER, RRF_RT_REG_SZ},
        UI::Shell::{
            FOLDERID_Desktop, FOLDERID_Documents, FOLDERID_Downloads, FOLDERID_Music,
            FOLDERID_Pictures, FOLDERID_Profile, FOLDERID_PublicDesktop, FOLDERID_Videos,
            SHGetKnownFolderPath, KF_FLAG_DONT_VERIFY,
        },
    },
};

use super::{reveal_path, search, search_in_explorer, shell_string, wide};

const LXSS: &str = r"Software\Microsoft\Windows\CurrentVersion\Lxss";

fn registry_string(key: &str, name: PCWSTR) -> Option<String> {
    let key = wide(key.as_ref());
    let mut buffer = [0u16; 256];
    let mut bytes = std::mem::size_of_val(&buffer) as u32;
    unsafe {
        RegGetValueW(
            HKEY_CURRENT_USER,
            PCWSTR(key.as_ptr()),
            name,
            RRF_RT_REG_SZ,
            None,
            Some(buffer.as_mut_ptr().cast()),
            Some(&mut bytes),
        )
        .ok()
        .ok()?;
    }
    String::from_utf16(&buffer[..(bytes as usize / 2).saturating_sub(1)]).ok()
}

fn default_distribution() -> Option<String> {
    let id = registry_string(LXSS, w!("DefaultDistribution"))?;
    registry_string(&format!(r"{LXSS}\{id}"), w!("DistributionName"))
        .filter(|name| !name.is_empty() && !name.contains(['/', '\\', ':', '?']))
}

pub(super) fn known_folder(id: &GUID) -> Option<PathBuf> {
    let path = unsafe { SHGetKnownFolderPath(id, KF_FLAG_DONT_VERIFY, None) }.ok()?;
    let folder = shell_string(path);
    (!folder.is_empty()).then(|| PathBuf::from(folder))
}

fn named_folder(name: &str) -> Option<PathBuf> {
    let id = match name.to_ascii_lowercase().as_str() {
        "desktop" | "桌面" => FOLDERID_Desktop,
        "downloads" | "下载" => FOLDERID_Downloads,
        "documents" | "文档" | "我的文档" => FOLDERID_Documents,
        "pictures" | "图片" => FOLDERID_Pictures,
        "music" | "音乐" => FOLDERID_Music,
        "videos" | "视频" => FOLDERID_Videos,
        _ => return None,
    };
    known_folder(&id)
}

fn common_roots() -> Vec<PathBuf> {
    let mut roots = Vec::new();
    for path in std::env::current_dir().ok().into_iter().chain(
        [
            FOLDERID_Profile,
            FOLDERID_Desktop,
            FOLDERID_PublicDesktop,
            FOLDERID_Downloads,
            FOLDERID_Documents,
            FOLDERID_Pictures,
            FOLDERID_Music,
            FOLDERID_Videos,
        ]
        .iter()
        .filter_map(known_folder),
    ) {
        if !roots.contains(&path) {
            roots.push(path);
        }
    }
    roots
}

fn mounted_drive(path: &str) -> Option<String> {
    let path = path.strip_prefix('/')?;
    let mount = path
        .strip_prefix("mnt/")
        .or_else(|| path.strip_prefix("cygdrive/"));
    let path = mount.unwrap_or(path);
    let (drive, rest) = path.split_once('/').unwrap_or((path, ""));
    if drive.len() != 1 || !drive.as_bytes()[0].is_ascii_alphabetic() {
        return None;
    }
    // /x/ is a Git Bash drive. A single bare /x can also be a Linux directory.
    if mount.is_none() && !path.contains('/') {
        return None;
    }
    Some(format!(
        "{}:\\{}",
        drive.to_ascii_uppercase(),
        rest.replace('/', "\\")
    ))
}

enum Location {
    Absolute(PathBuf),
    Linux(String),
    Relative(String),
}

fn parse(text: &str) -> Option<Location> {
    if text.len() > 4096 || text.chars().any(char::is_control) {
        return None;
    }
    let path = if text
        .get(..5)
        .is_some_and(|prefix| prefix.eq_ignore_ascii_case("file:"))
    {
        reqwest::Url::parse(text).ok()?.to_file_path().ok()?
    } else if text == "~" {
        known_folder(&FOLDERID_Profile)?
    } else if let Some(rest) = text.strip_prefix("~/").or_else(|| text.strip_prefix("~\\")) {
        known_folder(&FOLDERID_Profile)?.join(rest.replace('/', "\\"))
    } else if let Some((var, suffix)) = text.strip_prefix('%').and_then(|rest| rest.split_once('%'))
    {
        if suffix.is_empty() || suffix.starts_with(['/', '\\']) {
            let mut base = std::env::var(var).ok()?;
            if !Path::new(&base).is_absolute() {
                return None;
            }
            base.push_str(&suffix.replace('/', "\\"));
            PathBuf::from(base)
        } else {
            return None;
        }
    } else if text.starts_with('/') && !text.starts_with("//") {
        match mounted_drive(text) {
            Some(drive) => PathBuf::from(drive),
            None => return valid_parts(text).then(|| Location::Linux(text.to_owned())),
        }
    } else {
        let text = text.replace('/', "\\");
        let (head, rest) = text.split_once('\\').unwrap_or((&text, ""));
        if matches!(text.as_bytes(), [drive, b':'] if drive.is_ascii_alphabetic()) {
            PathBuf::from(format!("{text}\\"))
        } else if let Some(folder) = named_folder(head) {
            folder.join(rest.trim_start_matches('\\'))
        } else {
            PathBuf::from(text)
        }
    };
    let normalized = path.to_str()?;
    if path.is_absolute() {
        return match path.components().next()? {
            Component::Prefix(prefix)
                if !matches!(prefix.kind(), Prefix::DeviceNS(_) | Prefix::Verbatim(_)) =>
            {
                Some(Location::Absolute(path))
            }
            _ => None,
        };
    }
    if path.has_root() {
        return None;
    }
    valid_parts(normalized).then(|| Location::Relative(normalized.to_owned()))
}

fn valid_parts(text: &str) -> bool {
    !text.is_empty() && !text.chars().any(|ch| "<>:\"|?*".contains(ch))
}

fn parts(path: &str) -> Vec<&str> {
    path.split(['/', '\\'])
        .filter(|part| !part.is_empty() && !matches!(*part, "." | ".."))
        .take(33)
        .collect()
}

pub(super) fn sibling_rank(name: &str, needle: &str) -> Option<u8> {
    if name == needle {
        Some(0)
    } else if name.starts_with(needle) {
        Some(1)
    } else if name.contains(needle) {
        Some(2)
    } else {
        None
    }
}

fn scoped_matches(base: &Path, tail: &[&str], budget: &mut usize) -> Vec<(u16, PathBuf)> {
    let mut candidates = vec![(0, base.to_owned())];
    for (index, part) in tail.iter().enumerate() {
        let mut next = Vec::new();
        let final_part = index + 1 == tail.len();
        let needle = part.to_lowercase();
        for (score, dir) in candidates {
            let exact = dir.join(part);
            if (final_part && exact.exists()) || (!final_part && exact.is_dir()) {
                next.push((score, exact));
                continue;
            }
            let Ok(entries) = dir.read_dir() else {
                continue;
            };
            for entry in entries.take((*budget).min(256)) {
                *budget -= 1;
                let Ok(entry) = entry else { continue };
                let name = entry.file_name().to_string_lossy().to_lowercase();
                if let Some(rank) = sibling_rank(&name, &needle) {
                    let path = entry.path();
                    if final_part || path.is_dir() {
                        next.push((score + u16::from(rank), path));
                    }
                }
            }
        }
        next.sort_unstable();
        next.dedup();
        next.truncate(8);
        candidates = next;
        if candidates.is_empty() {
            break;
        }
    }
    candidates
}

fn unique_best(mut candidates: Vec<(u16, PathBuf)>) -> Option<PathBuf> {
    candidates.sort_unstable();
    candidates.dedup();
    let (score, first) = candidates.first()?;
    if candidates.get(1).is_some_and(|(other, _)| other == score) {
        return None;
    }
    Some(first.clone())
}

fn absolute(path: &Path) -> Result<(), String> {
    if path.exists() {
        return reveal_path(path);
    }
    let Some(parent) = path.ancestors().skip(1).find(|part| part.is_dir()) else {
        return Err("找不到该路径的盘符、共享目录或上级文件夹。".into());
    };
    let rest = path.strip_prefix(parent).unwrap_or(path).to_string_lossy();
    let tail = parts(&rest);
    if tail.is_empty() || tail.len() > 32 || tail.iter().any(|part| !valid_parts(part)) {
        return Err("找不到该路径。".into());
    }
    if let Some(match_path) = unique_best(scoped_matches(parent, &tail, &mut 768)) {
        return reveal_path(&match_path);
    }
    search_in_explorer(&tail, Some(parent))
}

fn relative(path: &str) -> Result<(), String> {
    let tail = parts(path);
    if tail.is_empty() || tail.len() > 32 {
        return Err("请输入文件名或路径。".into());
    }
    let roots = common_roots();
    let mut exact: Vec<_> = roots
        .iter()
        .map(|root| root.join(path))
        .filter(|path| path.exists())
        .collect();
    exact.sort_unstable();
    exact.dedup();
    if let [only] = exact.as_slice() {
        return reveal_path(only);
    }
    if exact.len() > 1 {
        return search_in_explorer(&tail, None);
    }

    let mut budget = 1536;
    let mut matches = Vec::new();
    for root in &roots {
        matches.extend(scoped_matches(root, &tail, &mut budget));
    }
    matches.extend(search::indexed_locations(&tail));
    if let Some(path) = unique_best(matches) {
        return reveal_path(&path);
    }
    search_in_explorer(&tail, None)
}

pub(super) fn reveal(text: &str) -> Result<(), String> {
    match parse(text).ok_or("请输入有效的文件名、Windows 路径或 Linux 路径。")? {
        Location::Absolute(path) => absolute(&path),
        Location::Relative(path) => relative(&path),
        Location::Linux(path) => {
            if let Some(distro) = default_distribution() {
                let target = PathBuf::from(format!(
                    r"\\wsl.localhost\{distro}{}",
                    path.replace('/', "\\")
                ));
                if target.exists() {
                    return reveal_path(&target);
                }
                let legacy = PathBuf::from(format!(r"\\wsl$\{distro}{}", path.replace('/', "\\")));
                if legacy.exists() {
                    return reveal_path(&legacy);
                }
                if let Some(root) = [target, legacy]
                    .into_iter()
                    .find(|root| root.ancestors().any(Path::is_dir))
                {
                    return absolute(&root);
                }
            }
            relative(path.trim_start_matches('/'))
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn recognizes_windows_and_linux_path_forms() {
        for (text, target) in [
            (r"D:\work/src", r"D:\work\src"),
            ("D:", r"D:\"),
            ("/mnt/d/work/src", r"D:\work\src"),
            ("/d/work/src", r"D:\work\src"),
            ("/cygdrive/d/work/src", r"D:\work\src"),
            ("file:///D:/work/a%20b", r"D:\work\a b"),
            ("//server/share/test", r"\\server\share\test"),
        ] {
            assert!(
                matches!(parse(text.trim()), Some(Location::Absolute(path)) if path == Path::new(target)),
                "{text}"
            );
        }
        assert!(matches!(parse("/home/user/work"), Some(Location::Linux(_))));
        assert!(matches!(parse("src/main.rs"), Some(Location::Relative(_))));
        assert!(parse(r"\\.\PhysicalDrive0").is_none());
        assert!(parse(r"\\?\GLOBALROOT\Device").is_none());
    }

    #[test]
    fn resolves_partial_components_and_keeps_ties_ambiguous() {
        let root = tempfile::tempdir().unwrap();
        let dir = root.path().join("Project Files");
        std::fs::create_dir(&dir).unwrap();
        let file = dir.join("report-final.pdf");
        std::fs::write(&file, []).unwrap();
        let find = || unique_best(scoped_matches(root.path(), &["proj", "report"], &mut 64));
        assert_eq!(find(), Some(file));
        std::fs::write(dir.join("report-draft.pdf"), []).unwrap();
        assert_eq!(find(), None);
    }
}
