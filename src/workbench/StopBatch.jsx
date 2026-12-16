import React, { useEffect, useRef, useState } from "react";

export function StopBatch({ request, process, onClose }) {
  const dialog = useRef(null);
  const [groups, setGroups] = useState({});
  const [selection, setSelection] = useState("");
  const [notice, setNotice] = useState("");
  const [result, setResult] = useState(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    dialog.current.showModal();
    let active = true;
    const query = process
      ? request("familyTargets", { pid: process.pid, startedAt: process.startedAt }).then(targets => ({ Family: targets }))
      : request("sweepTargets");
    query.then(values => {
      if (!active) return;
      setGroups(values);
      if (process) setSelection("Family");
    }).catch(error => { if (active) setNotice(String(error)); });
    return () => { active = false; };
  }, [request, process]);

  const targets = groups[selection] ?? [];
  async function stop() {
    setBusy(true);
    setNotice("");
    try {
      setResult(await request("stopBatch", targets));
    } catch (error) {
      setNotice(String(error));
    } finally {
      setBusy(false);
    }
  }
  return <dialog ref={dialog} onClose={onClose} onCancel={event => { if (busy) event.preventDefault(); }} aria-labelledby="batch-title">
    <header><h2 id="batch-title">{process ? "Stop process family" : "Fast Kill"}</h2><form method="dialog"><button disabled={busy}>Close</button></form></header>
    {!process && <div className="toolbar"><label>Runtime <select value={selection} disabled={busy} onChange={event => { setSelection(event.target.value); setResult(null); }}>
      <option value="">Choose a runtime</option>
      {Object.keys(groups).sort().map(name => <option key={name} value={name}>{name}</option>)}
    </select></label></div>}
    {!process && <p>Targets are current listening processes in the selected runtime.</p>}
    {notice && <p className="notice" role="status">{notice}</p>}
    <ul>{targets.map(target => <li key={target.pid}><strong>{target.name || "Process"}</strong> · PID {target.pid}{target.warning && ` · ${target.warning}`}</li>)}</ul>
    {result && <ul role="status">{result.map(item => <li key={item.pid}>PID {item.pid} · {item.error || "Stopped"}</li>)}</ul>}
    {targets.length > 0 && !result && <div className="dialog-actions"><button className="danger" disabled={busy} onClick={stop}>{busy ? "Stopping…" : `Force stop ${targets.length} processes`}</button></div>}
  </dialog>;
}
