import React, { useCallback, useEffect, useRef, useState } from "react";
import { memory } from "./Overview.jsx";

const GIB = 1073741824;
const limits = [
  { key: "keepFree", label: "RAM to keep free", unit: "GiB", scale: GIB, step: 0.5, min: 0, note: machine => ` for ${memory(machine.ram)} of RAM.` },
  { key: "jobs", label: "Jobs at once", step: 1, min: 1, note: machine => ` for ${machine.threads} threads and ${memory(machine.ram)} of RAM.` },
  { key: "disk", label: "Disk limit", unit: "%", step: 1, min: 1, max: 100, note: machine => ` for ${machine.hardDisk ? "a hard disk" : "a solid-state drive"}. No command starts while something waits for the disk this much of the time. 100% turns it off.` },
  { key: "hold", label: "Longest hold", unit: "min", step: 1, min: 1, note: () => ". A command that runs longer no longer holds up the others." },
];

function Limit({ limit, state, onSave }) {
  const { key, label, unit, scale = 1, step, min, max, note } = limit;
  const saved = String(state.limits[key] / scale);
  const [text, setText] = useState(saved);
  const [error, setError] = useState("");
  useEffect(() => { setText(saved); }, [saved]);
  async function save(value) {
    setError("");
    const changes = { ...state.changes };
    delete changes[key];
    if (value != null) changes[key] = value;
    try {
      await onSave(changes);
    } catch (err) {
      setError(String(err));
    }
  }
  function commit() {
    if (text === saved) return;
    if (!text.trim() || !Number.isFinite(Number(text))) return setText(saved);
    if (key !== "keepFree" && key !== "disk" && !Number.isInteger(Number(text))) return setError("Use a whole number.");
    save(key === "keepFree" ? Math.round(Number(text) * scale) : Number(text));
  }
  const suggested = `${state.suggested[key] / scale}${unit === "%" || !unit ? unit ?? "" : ` ${unit}`}`;
  return <div className="setting limit">
    <label htmlFor={`limit-${key}`}><strong>{label}</strong><small>Suggested: {suggested}{note(state.machine)}</small>
      {error && <small className="problem" role="status">{error}</small>}</label>
    <div className="limit-value">
      {key in state.changes && <button onClick={() => save(null)}>Use suggested</button>}
      <input id={`limit-${key}`} type="number" inputMode="decimal" step={step} min={min} max={max} value={text}
        onChange={event => setText(event.target.value)} onBlur={commit} onKeyDown={event => { if (event.key === "Enter") commit(); }} />
      <span>{unit}</span>
    </div>
  </div>;
}

function TurnOn({ connections, onConfirm, onClose }) {
  const dialog = useRef(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => { dialog.current.showModal(); }, []);
  async function confirm() {
    setBusy(true);
    try {
      await onConfirm();
      dialog.current?.close();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  }
  const possible = connections.filter(({ problem }) => !problem);
  return <dialog ref={dialog} className="wide" onClose={onClose} aria-labelledby="queue-on" onCancel={event => { if (busy) event.preventDefault(); }}>
    <header><h2 id="queue-on">Turn on the queue?</h2></header>
    <p>{possible.length ? "PortBeacon adds one entry to each of these files. The rest of the file stays as it is, and turning the queue off puts it back." : "Neither Claude Code nor Codex was found, so there is nothing to connect."}</p>
    <dl className="files">{connections.map(({ agent, path, adds, problem }) => <React.Fragment key={agent + path}>
      <dt>{agent}{path && <> · {path}</>}</dt><dd>{problem || adds}</dd>
    </React.Fragment>)}</dl>
    {error && <p className="notice" role="status">{error}</p>}
    <div className="dialog-actions"><button disabled={busy} onClick={() => dialog.current.close()}>Cancel</button>
      <button disabled={busy || !possible.length} onClick={confirm}>{busy ? "Connecting…" : "Turn on"}</button></div>
  </dialog>;
}

export function QueueSettings({ request }) {
  const [state, setState] = useState(null);
  const [asking, setAsking] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const read = useCallback(() => request("gate").then(setState), [request]);
  useEffect(() => { read().catch(err => setError(String(err))); }, [read]);
  if (!state) return error && <p className="notice" role="status">{error}</p>;

  async function change(params) {
    setPending(true);
    setError("");
    try {
      await request("gateSet", params);
    } finally {
      // A file that cannot be changed does not stop the others, so look again either way.
      await read().catch(err => setError(String(err)));
      setPending(false);
    }
  }
  return <>
    <div className="settings-list sheet">
      <label className="setting"><span><strong>Queue heavy commands from agents</strong><small>Builds, tests and containers that Claude Code or Codex start wait while this machine is busy, and start by themselves when there is room.</small></span>
        <input type="checkbox" checked={state.on} disabled={pending} onChange={event => event.target.checked ? setAsking(true) : change({ on: false }).catch(err => setError(String(err)))} />
      </label>
      {state.on && <div className="setting"><ul className="connections">{state.connections.map(({ agent, path, connected, problem }) =>
        <li key={agent + path}><strong>{agent}</strong> <span className={connected ? "" : "problem"}>{connected ? "connected" : problem || "not connected"}</span>{path && <div className="path tail" title={path}><bdi>{path}</bdi></div>}</li>)}</ul>
        {state.connections.some(({ connected, problem }) => !connected && !problem) && <button disabled={pending} onClick={() => setAsking(true)}>Connect…</button>}</div>}
      {limits.map(limit => <Limit key={limit.key} limit={limit} state={state} onSave={changes => change({ changes })} />)}
    </div>
    {error && <p className="notice" role="status">{error}</p>}
    {state.on && <p>Claude sessions that are already open join the queue when they are started again. Codex joins with its next command.</p>}
    {asking && <TurnOn connections={state.connections.filter(({ connected }) => !connected)} onConfirm={() => change({ on: true })} onClose={() => setAsking(false)} />}
  </>;
}
