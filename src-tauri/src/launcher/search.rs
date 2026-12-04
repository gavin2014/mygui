use std::path::PathBuf;
use windows::{
    core::{w, Result, GUID, PCWSTR},
    Win32::System::{
        Com::{
            CLSIDFromProgID, CoCreateInstance, IDispatch, CLSCTX_INPROC_SERVER, DISPATCH_METHOD,
            DISPPARAMS,
        },
        Variant::{VariantToStringAlloc, VARIANT},
    },
};

use super::shell_string;

fn call(object: &IDispatch, method: PCWSTR, args: &mut [VARIANT]) -> Result<VARIANT> {
    let iid = GUID::zeroed();
    let mut id = 0;
    let mut output = VARIANT::default();
    let params = DISPPARAMS {
        rgvarg: args.as_mut_ptr(),
        cArgs: args.len() as u32,
        ..Default::default()
    };
    unsafe {
        object.GetIDsOfNames(&iid, &method, 1, 0, &mut id)?;
        object.Invoke(
            id,
            &iid,
            0,
            DISPATCH_METHOD,
            &params,
            Some(&mut output),
            None,
            None,
        )?;
    }
    Ok(output)
}

const LIMIT: i32 = 24;

fn indexed_paths(query: &str) -> Result<String> {
    let recordset: IDispatch = unsafe {
        let clsid = CLSIDFromProgID(w!("ADODB.Recordset"))?;
        CoCreateInstance(&clsid, None, CLSCTX_INPROC_SERVER)?
    };
    // IDispatch accepts positional parameters in reverse order.
    call(
        &recordset,
        w!("Open"),
        &mut [
            VARIANT::from(1i32),
            VARIANT::from(1i32),
            VARIANT::from(0i32),
            VARIANT::from("Provider=Search.CollatorDSO;Extended Properties='Application=Windows';"),
            VARIANT::from(query),
        ],
    )?;
    let rows = call(
        &recordset,
        w!("GetString"),
        &mut [
            VARIANT::from(""),
            VARIANT::from("\n"),
            VARIANT::from(""),
            VARIANT::from(LIMIT),
            VARIANT::from(2i32),
        ],
    )?;
    unsafe { VariantToStringAlloc(&rows) }.map(shell_string)
}

fn quoted(text: &str) -> String {
    text.replace('\'', "''")
}

pub(super) fn indexed_locations(parts: &[&str], fuzzy: bool) -> Vec<(u16, PathBuf)> {
    let Some((name, folders)) = parts.split_last() else {
        return Vec::new();
    };
    let name = quoted(name);
    let mut parent_filter = String::new();
    for folder in folders {
        parent_filter.push_str(&format!(" AND System.ItemUrl LIKE '%{}%'", quoted(folder)));
    }
    for (rank, condition) in [
        format!("= '{name}'"),
        format!("LIKE '{name}%'"),
        format!("LIKE '%{name}%'"),
    ]
    .into_iter()
    .enumerate()
    .take(if fuzzy { 3 } else { 1 })
    {
        let query = format!("SELECT TOP {LIMIT} System.ItemUrl FROM SYSTEMINDEX WHERE System.FileName {condition}{parent_filter}");
        let Ok(rows) = indexed_paths(&query) else {
            continue;
        };
        let paths: Vec<_> = rows
            .lines()
            .filter_map(|url| {
                let raw = url.strip_prefix("file:")?;
                let raw = raw.strip_prefix("///").unwrap_or(raw);
                let path = PathBuf::from(raw.replace('/', "\\"));
                if !path.is_absolute() {
                    return None;
                }
                let actual = path.file_name()?.to_str()?.to_lowercase();
                let name = parts.last()?.to_lowercase();
                let name_rank = super::location::sibling_rank(&actual, &name)?;
                if !fuzzy && name_rank != 0 {
                    return None;
                }
                let mut parents = path.parent()?.components().rev();
                let mut score = u16::from(name_rank);
                for folder in folders.iter().rev() {
                    let folder = folder.to_lowercase();
                    let matched = parents.by_ref().find_map(|parent| {
                        super::location::sibling_rank(
                            &parent.as_os_str().to_string_lossy().to_lowercase(),
                            &folder,
                        )
                    })?;
                    score += u16::from(matched);
                }
                path.exists().then_some((score, path))
            })
            .collect();
        if !paths.is_empty() || rank == 2 {
            return paths;
        }
    }
    Vec::new()
}
