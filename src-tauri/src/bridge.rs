use std::collections::HashMap;
use std::sync::{Arc, Mutex as StdMutex};
use std::time::Duration;

use serde::Deserialize;
use serde_json::{json, Value};
use tauri::async_runtime::{Mutex, Receiver};
use tauri::{AppHandle, Manager, State};
use tauri_plugin_shell::{
    process::{CommandChild, CommandEvent},
    ShellExt,
};
use tokio::sync::oneshot;

/// Longer than the core gives any call, so its own error arrives first.
const REPLY_TIMEOUT: Duration = Duration::from_secs(45);

#[derive(Default)]
pub struct Bridge(Mutex<Option<Connection>>);

/// Requests waiting for their reply, by ID. `None` once the core has exited.
type Pending = Arc<StdMutex<Option<HashMap<u64, oneshot::Sender<Reply>>>>>;

struct Connection {
    child: CommandChild,
    pending: Pending,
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
        let pending: Pending = Arc::new(StdMutex::new(Some(HashMap::new())));
        tauri::async_runtime::spawn(deliver(events, pending.clone()));
        Ok(Self {
            child,
            pending,
            next_id: 1,
        })
    }

    fn exited(&self) -> bool {
        self.pending.lock().unwrap().is_none()
    }

    /// Writes a request and returns where its reply will arrive.
    fn send(&mut self, method: &str, params: Value) -> Result<oneshot::Receiver<Reply>, String> {
        let id = self.next_id;
        self.next_id += 1;
        let mut frame =
            serde_json::to_vec(&json!({ "id": id, "method": method, "params": params }))
                .map_err(|err| err.to_string())?;
        if frame.len() > 256 * 1024 - 1 {
            return Err("Go request exceeds the IPC limit".into());
        }
        frame.push(b'\n');
        let (reply, receiver) = oneshot::channel();
        self.pending
            .lock()
            .unwrap()
            .as_mut()
            .ok_or("Go core exited")?
            .insert(id, reply);
        self.child
            .write(&frame)
            .map_err(|err| format!("Write to Go core: {err}"))?;
        Ok(receiver)
    }
}

/// Hands each reply to the request that is waiting for it. Replies arrive in
/// any order: the core answers a cached read while a container is stopping.
async fn deliver(mut events: Receiver<CommandEvent>, pending: Pending) {
    while let Some(event) = events.recv().await {
        match event {
            CommandEvent::Stdout(line) => match serde_json::from_slice::<Reply>(&line) {
                Ok(reply) => {
                    let waiting = pending
                        .lock()
                        .unwrap()
                        .as_mut()
                        .and_then(|waiting| waiting.remove(&reply.id));
                    if let Some(waiting) = waiting {
                        let _ = waiting.send(reply);
                    }
                }
                Err(err) => eprintln!("PortBeacon: decode Go reply: {err}"),
            },
            CommandEvent::Stderr(line) => {
                eprintln!("PortBeacon Go core: {}", String::from_utf8_lossy(&line));
            }
            CommandEvent::Error(err) => eprintln!("PortBeacon Go core: {err}"),
            CommandEvent::Terminated(_) => break,
            _ => {}
        }
    }
    // Dropping the senders fails every request still waiting.
    pending.lock().unwrap().take();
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
            | "projects"
            | "gate"
            | "gateJob"
            | "gateSet"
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
    let (reply, pending) = {
        let mut session = bridge.0.lock().await;
        if session.as_ref().is_none_or(Connection::exited) {
            *session = Some(Connection::open(&app)?);
        }
        let session = session.as_mut().expect("sidecar connected");
        (session.send(&method, params)?, session.pending.clone())
    };
    let Ok(reply) = tokio::time::timeout(REPLY_TIMEOUT, reply).await else {
        // The core answers every call sooner than this, so it is stuck. The
        // next request starts a new one, unless another already did.
        let mut session = bridge.0.lock().await;
        if let Some(stuck) = session.take_if(|open| Arc::ptr_eq(&open.pending, &pending)) {
            let _ = stuck.child.kill();
        }
        return Err("Go core timed out".into());
    };
    let reply = reply.map_err(|_| "Go core exited")?;
    match reply.error {
        Some(err) => Err(err),
        None => Ok(reply.result),
    }
}
