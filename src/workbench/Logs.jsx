import React, { useEffect, useRef, useState } from "react";

export function Logs({ request, source, onClose }) {
  const dialog = useRef(null);
  const [snapshot, setSnapshot] = useState(null);
  const [error, setError] = useState("");
  const [filter, setFilter] = useState("");
  const [paused, setPaused] = useState(false);
  const display = useRef(null);
  useEffect(() => {
    dialog.current.showModal();
    let active = true;
    let stream;
    let timer;
    function close(id) {
      void request("logsClose", { id }).catch(() => {});
    }
    async function update() {
      try {
        const result = await request("logsRead", { id: stream });
        if (!active) return;
        setSnapshot(result);
        if (result.running) timer = setTimeout(update, 750);
      } catch (err) {
        if (active) setError(String(err));
      }
    }
    request("logsOpen", { group: source.group, id: source.id }).then(id => {
      if (!active) {
        close(id);
        return;
      }
      stream = id;
      update();
    }).catch(err => { if (active) setError(String(err)); });

    return () => {
      active = false;
      clearTimeout(timer);
      if (stream) close(stream);
    };
  }, [request, source]);

  useEffect(() => {
    if (!paused) display.current = snapshot;
  }, [paused, snapshot]);
  const visible = paused ? display.current : snapshot;
  const message = error || visible?.error;
  return <dialog ref={dialog} className="log-dialog" onClose={onClose} aria-labelledby="log-title">
    <header><h2 id="log-title">{source.name} logs</h2><form method="dialog"><button>Close</button></form></header>
    <div className="toolbar"><input type="search" aria-label="Filter log lines" placeholder="Filter log lines" value={filter} onChange={event => setFilter(event.target.value)} />
      <button onClick={() => setPaused(value => !value)}>{paused ? "Resume display" : "Pause display"}</button>
      <span role="status">{visible?.running ? "Streaming" : visible ? "Stream ended" : "Opening logs…"}</span>
    </div>
    {message && <p role="status" className="notice">{message}</p>}
    <pre className="log-output">{visible?.lines.filter(line => line.toLowerCase().includes(filter.toLowerCase())).join("\n")}</pre>
  </dialog>;
}
