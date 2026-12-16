use std::time::Duration;

use serde::Deserialize;
use serde_json::{json, Value};
use tauri::async_runtime::{Mutex, Receiver};
use tauri::{AppHandle, Manager, State};
use tauri_plugin_shell::{
    process::{CommandChild, CommandEvent},
    ShellExt,
};

#[derive(Default)]
pub struct Bridge(Mutex<Option<Connection>>);

struct Connection {
    child: CommandChild,
    events: Receiver<CommandEvent>,
    next_id: u64,
}

#[derive(Deserialize)]
struct Reply {
    id: u64,
    #[serde(default)]
    result: Value,
    error: Option<String>,
}

impl Connection {
    fn open(app: &AppHandle) -> Result<Self, String> {
        let (events, child) = app
            .shell()
            .sidecar("portbeacon-core")
            .map_err(|err| format!("Locate Go core: {err}"))?
            .spawn()
            .map_err(|err| format!("Start Go core: {err}"))?;
        Ok(Self {
            child,
            events,
            next_id: 1,
        })
    }

    async fn request(&mut self, method: &str, params: Value) -> Result<Reply, String> {
        let id = self.next_id;
        self.next_id += 1;
        let mut frame =
            serde_json::to_vec(&json!({ "id": id, "method": method, "params": params }))
                .map_err(|err| err.to_string())?;
        if frame.len() > 256 * 1024 - 1 {
            return Err("Go request exceeds the IPC limit".into());
        }
        frame.push(b'\n');
        self.child
            .write(&frame)
            .map_err(|err| format!("Write to Go core: {err}"))?;
        tokio::time::timeout(Duration::from_secs(12), async {
            while let Some(event) = self.events.recv().await {
                match event {
                    CommandEvent::Stdout(line) => {
                        let reply: Reply = serde_json::from_slice(&line)
                            .map_err(|err| format!("Decode Go reply: {err}"))?;
                        if reply.id != id {
                            return Err("Go reply did not match its request".into());
                        }
                        return Ok(reply);
                    }
                    CommandEvent::Stderr(line) => {
                        eprintln!("PortBeacon Go core: {}", String::from_utf8_lossy(&line));
                    }
                    CommandEvent::Error(err) => return Err(err),
                    CommandEvent::Terminated(_) => break,
                    _ => {}
                }
            }
            Err("Go core exited".into())
        })
        .await
        .map_err(|_| String::from("Go core timed out"))?
    }
}

#[tauri::command]
pub async fn go_request(
    app: AppHandle,
    bridge: State<'_, Bridge>,
    method: String,
    params: Option<Value>,
) -> Result<Value, String> {
    if !matches!(
        method.as_str(),
        "health"
            | "ports"
            | "history"
            | "clearHistory"
            | "processDetail"
            | "stopProcess"
            | "familyTargets"
            | "sweepTargets"
            | "stopBatch"
            | "metrics"
            | "aiTools"
            | "runtimes"
            | "ollamaUnload"
            | "dockerList"
            | "dockerAction"
            | "androidDevices"
            | "iosDevices"
            | "deviceAction"
            | "exportSnapshot"
            | "logsOpen"
            | "logsRead"
            | "logsClose"
    ) {
        return Err("Unsupported Go operation".into());
    }
    let params = if method == "exportSnapshot" {
        let directory = app.path().download_dir().map_err(|err| err.to_string())?;
        json!({ "directory": directory, "format": params.and_then(|value| value.get("format").cloned()) })
    } else {
        params.unwrap_or(Value::Null)
    };
    let mut session = bridge.0.lock().await;
    if session.is_none() {
        *session = Some(Connection::open(&app)?);
    }
    let reply = session
        .as_mut()
        .expect("sidecar connected")
        .request(&method, params)
        .await;
    match reply {
        Ok(Reply {
            error: Some(err), ..
        }) => Err(err),
        Ok(reply) => Ok(reply.result),
        Err(err) => {
            session.take();
            Err(err)
        }
    }
}
