import React, { useEffect, useRef, useState } from "react";
import { Logs } from "./Logs.jsx";

export function Docker({ request }) {
  const [containers, setContainers] = useState(null);
  const [error, setError] = useState("");
  const [target, setTarget] = useState(null);
  const [logSource, setLogSource] = useState(null);
  const [busy, setBusy] = useState(false);
  const [filter, setFilter] = useState("");
  const [updated, setUpdated] = useState(0);
  const dialog = useRef(null);
  useEffect(() => {
    let active = true;
    let timer;
    async function refresh() {
      try {
        const data = await request("dockerList");
        if (active) {
          setContainers(data);
          setError("");
        }
      } catch (err) {
        if (active) setError(String(err));
      } finally {
        if (active) timer = setTimeout(refresh, 6000);
      }
    }
    refresh();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [request, updated]);

  useEffect(() => {
    if (target && !dialog.current.open) dialog.current.showModal();
  }, [target]);

  async function apply() {
    setBusy(true);
    try {
      await request("dockerAction", { id: target.container.ID, action: target.action });
      dialog.current.close();
      setUpdated(time => time + 1);
    } catch (err) {
      setTarget({ ...target, error: String(err) });
    } finally {
      setBusy(false);
    }
  }

  const groups = new Map();
  for (const row of containers ?? []) {
    const text = `${row.Names} ${row.Image} ${row.Project} ${row.State} ${row.Ports}`.toLowerCase();
    if (!text.includes(filter.trim().toLowerCase())) continue;
    const project = row.Project || "Standalone containers";
    if (!groups.has(project)) groups.set(project, []);
    groups.get(project).push(row);
  }
  return <>
    <div className="section-title"><div><h2>Docker</h2><p>Containers and published ports on your local Docker socket.</p></div><button onClick={() => setUpdated(time => time + 1)}>Refresh</button></div>
    <div className="toolbar"><input type="search" aria-label="Filter containers" placeholder="Filter containers or Compose projects" value={filter} onChange={event => setFilter(event.target.value)} /></div>
    {error && <p className="notice" role="status">{error}</p>}
    <div className="sheet">
      <table>
        <thead><tr><th>Container</th><th>State</th><th>Published ports</th><th>Action</th></tr></thead>
        {Array.from(groups, ([project, rows]) => <tbody key={project}>
          <tr className="family"><th colSpan={4} scope="rowgroup">{project}</th></tr>
          {rows.map(row => <tr key={row.ID}>
            <td><strong>{row.Names}</strong><div className="path">{row.Image}</div></td>
            <td>{row.State}<div className="path">{row.Status}</div></td>
            <td className="docker-ports">{row.Ports || "—"}</td>
            <td><div className="container-actions">{(row.State === "running" ? ["stop", "restart"] : ["start"]).map(action =>
              <button key={action} onClick={() => setTarget({ container: row, action })}>{action}</button>
            )}<button onClick={() => setLogSource({ group: "docker", id: row.ID, name: row.Names })}>Logs</button></div></td>
          </tr>)}
        </tbody>)}
        {!groups.size && <tbody><tr><td className="empty" colSpan={4}>{error ? "Docker is unavailable." : containers ? "No matching containers." : "Loading containers…"}</td></tr></tbody>}
      </table>
    </div>
    {target && <dialog ref={dialog} onClose={() => setTarget(null)} aria-labelledby="docker-confirm" onCancel={event => { if (busy) event.preventDefault(); }}>
      <header><h2 id="docker-confirm">Confirm Docker action</h2></header>
      <p>{target.action} container <strong>{target.container.Names}</strong>?</p>
      {target.error && <p className="notice" role="status">{target.error}</p>}
      <div className="dialog-actions"><button disabled={busy} onClick={() => dialog.current.close()}>Cancel</button><button disabled={busy} onClick={apply}>{busy ? "Working…" : target.action}</button></div>
    </dialog>}
    {logSource && <Logs request={request} source={logSource} onClose={() => setLogSource(null)} />}
  </>;
}
