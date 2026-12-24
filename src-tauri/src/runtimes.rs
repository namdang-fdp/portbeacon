//! Development runtimes that share the emulator's shape: a thing you can
//! list, see the running state of, start or stop, and sometimes destroy.
//!
//! Every provider returns an empty list when its tool is missing, so a machine
//! without Ollama simply shows no Ollama rows — never an error. Providers are
//! deliberately limited to tools that exist on macOS, Linux and Windows alike;
//! `brew services` and `systemctl` are single-platform and stay out.
//!
//! Deliberately NOT here: SDK version lists (Java, .NET, Python). A toolchain
//! is not a process — there is nothing to start or stop, so a panel would only
//! restate what `java -version` already says.

use serde::Serialize;
use std::path::PathBuf;
use sysinfo::{ProcessRefreshKind, RefreshKind, System, UpdateKind};

#[derive(Serialize, Clone, Debug)]
pub struct Runtime {
    /// `<provider>:<native id>` — the action command dispatches on the prefix.
    pub id: String,
    /// Grouping label: "Ollama" or "JVM".
    pub kind: String,
    pub name: String,
    /// One identifying line: image, size, project path.
    pub meta: String,
    pub running: bool,
    pub can_start: bool,
    pub can_stop: bool,
}

/// First existing path, else the bare name so PATH still gets a chance.
/// GUI-launched apps inherit a minimal PATH, hence the explicit candidates.
pub(crate) fn tool(name: &str, candidates: &[&str]) -> PathBuf {
    candidates
        .iter()
        .map(PathBuf::from)
        .find(|p| p.exists())
        .unwrap_or_else(|| PathBuf::from(name))
}

fn ollama_bin() -> PathBuf {
    tool(
        "ollama",
        &[
            "/usr/local/bin/ollama",
            "/opt/homebrew/bin/ollama",
            "C:\\Program Files\\Ollama\\ollama.exe",
        ],
    )
}

/// Runs a tool and returns stdout, or `None` when it is absent or failed.
/// A missing tool is not an error here — it means "this machine has none".
fn output(bin: PathBuf, args: &[&str]) -> Option<String> {
    let out = crate::ports::cmd(bin).args(args).output().ok()?;
    out.status
        .success()
        .then(|| String::from_utf8_lossy(&out.stdout).into_owned())
}

// ——— Ollama ————————————————————————————————————————————————

/// `ollama list` is a padded table:
///
/// ```text
/// NAME              ID            SIZE      MODIFIED
/// llama3.1:8b       42182419e950  4.7 GB    2 weeks ago
/// ```
fn parse_ollama_list(stdout: &str) -> Vec<(String, String)> {
    stdout
        .lines()
        .skip(1) // header
        .filter_map(|line| {
            let cols: Vec<&str> = line.split_whitespace().collect();
            // NAME ID SIZE UNIT ...
            match cols.as_slice() {
                [name, _id, size, unit, ..] => Some((name.to_string(), format!("{size} {unit}"))),
                _ => None,
            }
        })
        .collect()
}

/// `ollama ps` has the same shape and lists only the loaded models.
fn parse_ollama_ps(stdout: &str) -> Vec<String> {
    stdout
        .lines()
        .skip(1)
        .filter_map(|l| l.split_whitespace().next().map(str::to_string))
        .collect()
}

fn ollama() -> Vec<Runtime> {
    let Some(list) = output(ollama_bin(), &["list"]) else {
        return vec![];
    };
    let loaded = output(ollama_bin(), &["ps"])
        .map(|s| parse_ollama_ps(&s))
        .unwrap_or_default();

    parse_ollama_list(&list)
        .into_iter()
        .map(|(name, size)| {
            let running = loaded.contains(&name);
            Runtime {
                id: format!("ollama:{name}"),
                kind: "Ollama".into(),
                name,
                meta: if running {
                    format!("{size} · loaded")
                } else {
                    size
                },
                running,
                // `ollama run` wants a prompt and a TTY; loading is the client's
                // job, so the panel only offers to unload.
                can_start: false,
                can_stop: running,
            }
        })
        .collect()
}

// ——— JVM build daemons —————————————————————————————————————

/// Gradle and Kotlin daemons survive the build that spawned them and routinely
/// hold gigabytes. They need no CLI to find — they are just processes — which
/// is what makes this provider work on every platform.
fn jvm_daemons() -> Vec<Runtime> {
    // Only argv and RSS are read below, so only those are collected: a full
    // `System::new_all()` also samples every process's CPU, disk and owner,
    // for a pass that is looking for two names.
    let sys = System::new_with_specifics(
        RefreshKind::nothing().with_processes(
            ProcessRefreshKind::nothing()
                .with_cmd(UpdateKind::Always)
                .with_memory(),
        ),
    );
    sys.processes()
        .values()
        .filter_map(|p| {
            let argv = crate::ports::argv(p).join(" ");

            let name = if argv.contains("KotlinCompileDaemon") {
                "Kotlin compile daemon"
            } else if argv.contains("GradleDaemon") || argv.contains("gradle.launcher.daemon") {
                "Gradle daemon"
            } else {
                return None;
            };

            let pid = p.pid().as_u32();
            Some(Runtime {
                id: format!("jvm:{pid}:{}", p.start_time()),
                kind: "JVM".into(),
                name: name.into(),
                meta: format!("{} MB · pid {pid}", p.memory() / 1_048_576),
                running: true,
                can_start: false,
                can_stop: true,
            })
        })
        .collect()
}

// ——— Commands ——————————————————————————————————————————————

#[tauri::command(async)]
pub fn list_runtimes() -> Vec<Runtime> {
    let mut all = ollama();
    all.extend(jvm_daemons());
    // Running first, then grouped by provider, then by name.
    all.sort_by(|a, b| (!a.running, &a.kind, &a.name).cmp(&(!b.running, &b.kind, &b.name)));
    all
}

#[tauri::command(async)]
pub fn runtime_action(id: String, action: String) -> Result<(), String> {
    let (provider, native) = id
        .split_once(':')
        .ok_or_else(|| format!("malformed runtime id: {id}"))?;

    let run = |bin: PathBuf, args: &[&str]| -> Result<(), String> {
        let out = crate::ports::cmd(bin)
            .args(args)
            .output()
            .map_err(|e| format!("{provider} not available: {e}"))?;
        if out.status.success() {
            Ok(())
        } else {
            Err(String::from_utf8_lossy(&out.stderr).trim().to_string())
        }
    };

    match (provider, action.as_str()) {
        ("ollama", "stop") => run(ollama_bin(), &["stop", native]),
        ("jvm", "stop") => {
            let (pid, started_at) = native
                .split_once(':')
                .and_then(|(pid, at)| Some((pid.parse().ok()?, at.parse().ok()?)))
                .ok_or_else(|| format!("bad pid: {native}"))?;
            crate::ports::kill_process(crate::ports::Target { pid, started_at })
        }
        _ => Err(format!("{provider} cannot {action}")),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_ollama_tables() {
        let list = "NAME              ID            SIZE      MODIFIED\n\
                    llama3.1:8b       42182419e950  4.7 GB    2 weeks ago\n\
                    qwen2.5:14b       7cdf5a0187d5  9.0 GB    3 days ago\n";
        assert_eq!(
            parse_ollama_list(list),
            vec![
                ("llama3.1:8b".to_string(), "4.7 GB".to_string()),
                ("qwen2.5:14b".to_string(), "9.0 GB".to_string()),
            ]
        );

        let ps = "NAME          ID            SIZE      PROCESSOR    UNTIL\n\
                  llama3.1:8b   42182419e950  6.1 GB    100% GPU     4 minutes from now\n";
        assert_eq!(parse_ollama_ps(ps), vec!["llama3.1:8b"]);
    }
}
