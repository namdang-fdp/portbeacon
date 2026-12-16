//! The Docker workspace uses the active Docker CLI context. Its list contains
//! only fields needed by the UI; log and stats queries are container-scoped.

use serde::{Deserialize, Serialize};
use std::collections::HashMap;
use std::io::{self, Read};
use std::net::IpAddr;
use std::process::{Child, Command, Stdio};
use std::sync::Mutex;
use tauri::{ipc::Channel, AppHandle, Manager, Runtime, State};

const LIST_FORMAT: &str = r#"{"id":{{json .ID}},"name":{{json .Names}},"image":{{json .Image}},"state":{{json .State}},"status":{{json .Status}},"project":{{json (.Label "com.docker.compose.project")}},"service":{{json (.Label "com.docker.compose.service")}},"ports":{{json .Ports}}}"#;
const MAX_LOG_LINE: usize = 16 * 1024;

#[derive(Deserialize)]
struct ContainerRow {
    id: String,
    name: String,
    image: String,
    state: String,
    status: String,
    project: String,
    service: String,
    ports: String,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Container {
    id: String,
    name: String,
    image: String,
    state: String,
    status: String,
    project: String,
    service: String,
    ports: Vec<PortBinding>,
}

#[derive(Debug, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
struct PortBinding {
    host: String,
    host_start: u16,
    host_end: u16,
    container_start: u16,
    container_end: u16,
    protocol: String,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Containers {
    local: bool,
    containers: Vec<Container>,
}

#[derive(Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Action {
    Start,
    Stop,
    Restart,
    Resume,
    Remove,
}

#[derive(Deserialize, Serialize)]
pub struct Stats {
    #[serde(rename(deserialize = "CPUPerc"))]
    cpu: String,
    #[serde(rename(deserialize = "MemUsage"))]
    memory: String,
    #[serde(rename(deserialize = "MemPerc"), default)]
    memory_percent: String,
}

#[derive(Serialize)]
#[serde(tag = "kind", rename_all = "snake_case")]
pub enum EventMessage {
    Changed,
    Ended,
}

#[derive(Serialize)]
#[serde(tag = "kind", rename_all = "snake_case")]
pub enum LogMessage {
    Lines { lines: Vec<String> },
    Ended { failed: bool },
}

#[derive(Default)]
pub struct Streams(Mutex<HashMap<u32, Child>>);

impl Streams {
    fn take(&self, id: u32) -> Option<Child> {
        self.0.lock().unwrap().remove(&id)
    }

    fn stop(&self, id: u32) {
        if let Some(child) = self.take(id) {
            terminate(child);
        }
    }

    pub fn stop_all(&self) {
        let children = std::mem::take(&mut *self.0.lock().unwrap());
        for child in children.into_values() {
            terminate(child);
        }
    }
}

fn terminate(mut child: Child) {
    let _ = child.kill();
    let _ = child.wait();
}

fn command() -> Command {
    crate::ports::cmd(crate::runtimes::tool(
        "docker",
        &[
            "/usr/local/bin/docker",
            "/opt/homebrew/bin/docker",
            "/Applications/Docker.app/Contents/Resources/bin/docker",
            "C:\\Program Files\\Docker\\Docker\\resources\\bin\\docker.exe",
        ],
    ))
}

fn output(args: &[&str]) -> Result<String, String> {
    let result = command()
        .args(args)
        .output()
        .map_err(|error| format!("Docker CLI: {error}"))?;
    if result.status.success() {
        return Ok(String::from_utf8_lossy(&result.stdout).into_owned());
    }
    let error = String::from_utf8_lossy(&result.stderr);
    if error.trim().is_empty() {
        Err(format!("Docker exited with {}", result.status))
    } else {
        Err(error.trim().to_owned())
    }
}

fn local_host(host: &str) -> bool {
    if host.starts_with("unix://") || host.starts_with("npipe://") {
        return true;
    }
    host.strip_prefix("tcp://")
        .and_then(|endpoint| endpoint.rsplit_once(':'))
        .is_some_and(|(address, _)| {
            address.eq_ignore_ascii_case("localhost")
                || address
                    .trim_matches(['[', ']'])
                    .parse::<IpAddr>()
                    .is_ok_and(|ip| ip.is_loopback())
        })
}

fn local_context() -> bool {
    // DOCKER_CONTEXT has precedence over DOCKER_HOST.
    if std::env::var("DOCKER_CONTEXT")
        .unwrap_or_default()
        .is_empty()
    {
        if let Ok(host) = std::env::var("DOCKER_HOST") {
            if !host.is_empty() {
                return local_host(&host);
            }
        }
    }
    output(&[
        "context",
        "inspect",
        "--format",
        "{{.Endpoints.docker.Host}}",
    ])
    .is_ok_and(|host| local_host(host.trim()))
}

fn range(value: &str) -> Option<(u16, u16)> {
    let (first, last) = value.split_once('-').unwrap_or((value, value));
    let (first, last) = (first.parse().ok()?, last.parse().ok()?);
    (first > 0 && first <= last).then_some((first, last))
}

fn port_bindings(ports: &str) -> Vec<PortBinding> {
    ports
        .split(',')
        .filter_map(|mapping| {
            let (host, target) = mapping.trim().split_once("->")?;
            let (address, host_ports) = host.rsplit_once(':')?;
            let (container_ports, protocol) = target.split_once('/')?;
            let (host_start, host_end) = range(host_ports)?;
            let (container_start, container_end) = range(container_ports)?;
            Some(PortBinding {
                host: address.trim_matches(['[', ']']).to_owned(),
                host_start,
                host_end,
                container_start,
                container_end,
                protocol: protocol.to_owned(),
            })
        })
        .collect()
}

fn valid_id(id: &str) -> bool {
    id.len() == 64 && id.bytes().all(|byte| byte.is_ascii_hexdigit())
}

fn parse_list(raw: &str) -> Result<Vec<Container>, String> {
    raw.lines()
        .filter(|line| !line.trim().is_empty())
        .map(|line| {
            let row: ContainerRow = serde_json::from_str(line)
                .map_err(|error| format!("Docker container list: {error}"))?;
            if !valid_id(&row.id) {
                return Err("Docker returned an invalid container ID".into());
            }
            Ok(Container {
                id: row.id,
                name: row.name,
                image: row.image,
                state: row.state,
                status: row.status,
                project: row.project,
                service: row.service,
                ports: port_bindings(&row.ports),
            })
        })
        .collect()
}

#[tauri::command]
pub async fn list_docker_containers() -> Result<Containers, String> {
    tauri::async_runtime::spawn_blocking(|| {
        let raw = output(&[
            "container",
            "ls",
            "--all",
            "--no-trunc",
            "--format",
            LIST_FORMAT,
        ])?;
        Ok(Containers {
            local: local_context(),
            containers: parse_list(&raw)?,
        })
    })
    .await
    .map_err(|error| error.to_string())?
}

#[tauri::command]
pub async fn docker_container_action(id: String, action: Action) -> Result<(), String> {
    if !valid_id(&id) {
        return Err("Invalid Docker container ID".into());
    }
    tauri::async_runtime::spawn_blocking(move || {
        let args: &[&str] = match action {
            Action::Start => &["container", "start", "--", &id],
            Action::Stop => &["container", "stop", "--", &id],
            Action::Restart => &["container", "restart", "--", &id],
            Action::Resume => &["container", "unpause", "--", &id],
            Action::Remove => &["container", "rm", "--force", "--", &id],
        };
        output(args).map(|_| ())
    })
    .await
    .map_err(|error| error.to_string())?
}

#[tauri::command]
pub async fn docker_container_stats(id: String) -> Result<Option<Stats>, String> {
    if !valid_id(&id) {
        return Err("Invalid Docker container ID".into());
    }
    tauri::async_runtime::spawn_blocking(move || {
        let raw = output(&[
            "container",
            "stats",
            "--no-stream",
            "--format",
            "{{json .}}",
            "--",
            &id,
        ])?;
        raw.lines()
            .find(|line| !line.trim().is_empty())
            .map(|line| {
                serde_json::from_str(line).map_err(|error| format!("Docker stats: {error}"))
            })
            .transpose()
    })
    .await
    .map_err(|error| error.to_string())?
}

/// Split output into bounded batches. Both streams use this reader so the
/// same child can be stopped and reaped on navigation or application exit.
fn read_batches(mut reader: impl Read, mut send: impl FnMut(Vec<String>) -> bool) -> bool {
    let mut buffer = [0; 8192];
    let mut partial = Vec::new();
    loop {
        let bytes = match reader.read(&mut buffer) {
            Ok(0) => return partial.is_empty() || send(vec![log_line(&partial)]),
            Ok(bytes) => bytes,
            Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
            Err(_) => return false,
        };
        let mut lines = Vec::new();
        for fragment in buffer[..bytes].split_inclusive(|&byte| byte == b'\n') {
            let (text, ends_line) = match fragment.strip_suffix(b"\n") {
                Some(text) => (text, true),
                None => (fragment, false),
            };
            let remaining = MAX_LOG_LINE.saturating_sub(partial.len());
            partial.extend_from_slice(&text[..text.len().min(remaining)]);
            if ends_line {
                lines.push(log_line(&partial));
                partial.clear();
            }
        }
        if !lines.is_empty() && !send(lines) {
            return false;
        }
    }
}

fn log_line(bytes: &[u8]) -> String {
    String::from_utf8_lossy(bytes.strip_suffix(b"\r").unwrap_or(bytes)).into_owned()
}

fn start_stream<R: Runtime>(
    app: AppHandle<R>,
    id: u32,
    mut command: Command,
    merge_stderr: bool,
    send: impl FnMut(Vec<String>) -> bool + Send + 'static,
    finished: impl FnOnce(bool) + Send + 'static,
) -> Result<(), String> {
    let (reader, writer) = io::pipe().map_err(|error| error.to_string())?;
    let stderr = if merge_stderr {
        Stdio::from(writer.try_clone().map_err(|error| error.to_string())?)
    } else {
        Stdio::null()
    };
    let streams = app.state::<Streams>();
    let mut children = streams.0.lock().unwrap();
    if children.contains_key(&id) {
        return Err("Docker stream already started".into());
    }
    let child = command
        .stdin(Stdio::null())
        .stdout(writer)
        .stderr(stderr)
        .spawn()
        .map_err(|error| format!("Docker CLI: {error}"))?;
    drop(command);
    children.insert(id, child);
    drop(children);

    std::thread::spawn(move || {
        let complete = read_batches(reader, send);
        if let Some(mut child) = app.state::<Streams>().take(id) {
            if !complete {
                let _ = child.kill();
            }
            let failed = !child.wait().is_ok_and(|status| status.success());
            finished(failed);
        }
    });
    Ok(())
}

fn list_event(action: &str) -> bool {
    matches!(
        action,
        "create"
            | "start"
            | "stop"
            | "die"
            | "destroy"
            | "restart"
            | "pause"
            | "unpause"
            | "rename"
            | "update"
    ) || action.starts_with("health_status")
}

#[tauri::command]
pub fn watch_docker_events<R: Runtime>(
    app: AppHandle<R>,
    events: Channel<EventMessage>,
) -> Result<(), String> {
    let mut docker = command();
    docker.args([
        "events",
        "--since",
        "5s",
        "--filter",
        "type=container",
        "--format",
        "{{.Action}}",
    ]);
    let notify = events.clone();
    start_stream(
        app,
        events.id(),
        docker,
        false,
        move |actions| {
            !actions.iter().any(|action| list_event(action))
                || notify.send(EventMessage::Changed).is_ok()
        },
        move |_| {
            let _ = events.send(EventMessage::Ended);
        },
    )
}

#[tauri::command]
pub fn stream_docker_logs<R: Runtime>(
    app: AppHandle<R>,
    id: String,
    follow: bool,
    logs: Channel<LogMessage>,
) -> Result<(), String> {
    if !valid_id(&id) {
        return Err("Invalid Docker container ID".into());
    }
    let mut docker = command();
    docker.args(["container", "logs", "--tail", "250"]);
    if follow {
        docker.arg("--follow");
    }
    docker.args(["--", &id]);
    let notify = logs.clone();
    start_stream(
        app,
        logs.id(),
        docker,
        true,
        move |lines| notify.send(LogMessage::Lines { lines }).is_ok(),
        move |failed| {
            let _ = logs.send(LogMessage::Ended { failed });
        },
    )
}

#[tauri::command]
pub fn stop_docker_stream(streams: State<'_, Streams>, channel_id: u32) {
    streams.stop(channel_id);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_compose_and_published_ranges_without_treating_exposed_ports_as_host_ports() {
        let id = "a1".repeat(32);
        let data = serde_json::json!({
            "id": id, "name": "shop-api", "image": "shop:dev", "state": "running",
            "status": "Up 1 minute", "project": "shop", "service": "api",
            "ports": "5432/tcp, 0.0.0.0:8000-8004->80-84/tcp, :::8000-8004->80-84/tcp, [::1]:9000->90/udp"
        });
        let list = parse_list(&data.to_string()).unwrap();
        let row = &list[0];
        assert_eq!((&*row.project, &*row.service), ("shop", "api"));
        assert_eq!(row.ports.len(), 3);
        assert_eq!(
            (row.ports[0].host_start, row.ports[0].host_end),
            (8000, 8004)
        );
        assert_eq!(row.ports[1].host, "::");
        assert_eq!(row.ports[2].protocol, "udp");
        assert!(!valid_id("--force"));
        assert!(parse_list("").unwrap().is_empty());
    }

    #[test]
    fn host_port_navigation_only_uses_local_endpoints() {
        assert!(local_host("unix:///var/run/docker.sock"));
        assert!(local_host("npipe:////./pipe/docker_engine"));
        assert!(local_host("tcp://[::1]:2375"));
        assert!(!local_host("ssh://dev@other-machine"));
        assert!(!local_host("tcp://10.0.0.1:2376"));
    }

    #[test]
    fn updates_only_on_container_status_changes() {
        assert!(list_event("destroy"));
        assert!(list_event("health_status: unhealthy"));
        assert!(!list_event("exec_start: sh"));
    }

    #[test]
    fn log_batches_keep_trailing_lines_and_bound_very_long_lines() {
        let input = format!("first\r\n{}\nlast", "a".repeat(MAX_LOG_LINE + 200));
        let mut result = Vec::new();
        assert!(read_batches(input.as_bytes(), |lines| {
            result.extend(lines);
            true
        }));
        assert_eq!(result[0], "first");
        assert_eq!(result[1].len(), MAX_LOG_LINE);
        assert_eq!(result[2], "last");
    }
}
