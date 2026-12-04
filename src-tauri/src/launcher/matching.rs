fn words(text: &str) -> impl Iterator<Item = &str> {
    text.split(|ch: char| !ch.is_alphanumeric())
        .filter(|word| !word.is_empty())
}

fn without_suffix(text: &str) -> &str {
    text.strip_suffix(".exe")
        .or_else(|| text.strip_suffix(".lnk"))
        .unwrap_or(text)
}

pub(super) struct AppQuery {
    label: String,
    compact: String,
}

impl AppQuery {
    pub(super) fn new(text: &str) -> Self {
        let label = text.to_lowercase();
        let label = without_suffix(&label).trim().to_owned();
        let compact = words(&label).collect();
        Self { label, compact }
    }
}

pub(super) struct ApplicationNames {
    label: String,
    compact: String,
    initials: String,
    aliases: Vec<String>,
}

impl ApplicationNames {
    pub(super) fn add_alias(&mut self, name: &str) {
        let alias = AppQuery::new(name).compact;
        if !alias.is_empty() && !self.aliases.contains(&alias) {
            self.aliases.push(alias);
        }
    }

    pub(super) fn new(name: &str, target: &str) -> Self {
        let AppQuery { label, compact } = AppQuery::new(name);
        let initials = words(&label)
            .filter_map(|word| word.chars().next())
            .collect();
        let mut aliases = Vec::new();
        let target = target.to_ascii_lowercase();
        // A named AppUserModelID often contains the executable or package name before its publisher ID.
        let identifier = without_suffix(target.split(['!', '_']).next().unwrap_or(&target));
        let identifier = identifier.strip_prefix("microsoft.").unwrap_or(identifier);
        if identifier.len() >= 3
            && identifier
                .chars()
                .all(|ch| ch.is_ascii_alphanumeric() || ".-".contains(ch))
        {
            aliases.push(words(identifier).collect());
        }
        let familiar: &[&str] = match compact.as_str() {
            "visualstudiocode" => &["vscode", "code"],
            "visualstudiocodeinsiders" => &["vscodeinsiders", "codeinsiders"],
            "googlechrome" => &["chrome", "谷歌浏览器"],
            "microsoftedge" => &["edge", "msedge", "微软浏览器"],
            "calculator" | "计算器" => &["calculator", "计算器", "calc"],
            "notepad" | "记事本" => &["notepad", "记事本"],
            "paint" | "画图" => &["paint", "画图", "mspaint"],
            "windows终端" | "windowsterminal" | "终端" | "terminal" => {
                &["windowsterminal", "terminal", "终端", "wt"]
            }
            "命令提示符" | "commandprompt" => &["命令提示符", "commandprompt", "cmd"],
            "远程桌面连接" | "remotedesktopconnection" | "mstsc" => &[
                "远程",
                "远程桌面",
                "远程桌面连接",
                "remotedesktopconnection",
                "rdp",
                "mstsc",
            ],
            "微信" | "wechat" | "weixin" => &["微信", "wechat", "weixin", "wx"],
            "企业微信" | "wecom" => &["企业微信", "wecom", "wxwork"],
            "钉钉" | "dingtalk" => &["钉钉", "dingtalk", "dingding", "dd"],
            _ => &[],
        };
        aliases.extend(familiar.iter().map(|alias| (*alias).to_owned()));
        Self {
            label,
            compact,
            initials,
            aliases,
        }
    }

    pub(super) fn rank(&self, query: &AppQuery) -> Option<u8> {
        let key = &query.compact;
        if key.is_empty() {
            return None;
        }
        if self.compact == *key {
            return Some(0);
        }
        if self.aliases.contains(key) {
            return Some(1);
        }
        let length = key.chars().count();
        if length < 2 {
            return None;
        }
        let mut remaining = words(&self.label);
        if words(&query.label).all(|part| remaining.by_ref().any(|word| word.starts_with(part))) {
            return Some(2);
        }
        if self.compact.starts_with(key) {
            return Some(2);
        }
        if self.initials == *key {
            return Some(3);
        }
        if self.compact.contains(key) {
            return Some(4);
        }
        if length >= 4
            && (self.aliases.iter().any(|alias| one_edit(alias, key))
                || one_edit(&self.compact, key)
                || words(&self.label).any(|word| one_edit(word, key)))
        {
            return Some(5);
        }
        if length >= 3 && subsequence(&self.compact, key) {
            return Some(6);
        }
        None
    }
}

fn one_edit(candidate: &str, query: &str) -> bool {
    if !(candidate.is_ascii() && query.is_ascii()) {
        return false;
    }
    let (long, short) = if candidate.len() >= query.len() {
        (candidate.as_bytes(), query.as_bytes())
    } else {
        (query.as_bytes(), candidate.as_bytes())
    };
    let difference = long.len() - short.len();
    if difference > 1 {
        return false;
    }
    let first = long.iter().zip(short).take_while(|(a, b)| a == b).count();
    if first == short.len() {
        return difference == 1;
    }
    if difference == 1 {
        return long[first + 1..] == short[first..];
    }
    long[first + 1..] == short[first + 1..]
        || (first + 1 < short.len()
            && long[first] == short[first + 1]
            && long[first + 1] == short[first]
            && long[first + 2..] == short[first + 2..])
}

fn subsequence(candidate: &str, query: &str) -> bool {
    let mut letters = candidate.chars();
    query
        .chars()
        .all(|ch| letters.by_ref().any(|letter| letter == ch))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn ranks_aliases_words_initials_and_typos() {
        let code = ApplicationNames::new("Visual Studio Code", "VSCode");
        for (query, rank) in [
            ("VISUAL Studio-Code", 0),
            ("code.exe", 1),
            ("vis stu", 2),
            ("vsc", 3),
        ] {
            assert_eq!(code.rank(&AppQuery::new(query)), Some(rank));
        }
        let chrome = ApplicationNames::new("Google Chrome", "Chrome");
        assert_eq!(chrome.rank(&AppQuery::new("chorme")), Some(5));
        assert_eq!(chrome.rank(&AppQuery::new("谷歌浏览器")), Some(1));
        assert_eq!(chrome.rank(&AppQuery::new("unrelated")), None);
        for name in ["远程桌面连接", "Remote Desktop Connection"] {
            let remote = ApplicationNames::new(name, "mstsc.exe");
            assert_eq!(remote.rank(&AppQuery::new("远程")), Some(1));
        }
    }
}
