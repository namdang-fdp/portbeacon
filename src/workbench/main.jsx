import React, { useEffect, useRef, useState } from "react";
import { Docker } from "./Docker.jsx";
import { Devices } from "./Devices.jsx";
import { Tools } from "./Tools.jsx";
import { StopBatch } from "./StopBatch.jsx";
import { Settings } from "./Settings.jsx";
import { initialPreference, writePreference } from "./preferences.js";
import { createRoot } from "react-dom/client";
import { invoke } from "@tauri-apps/api/core";
import "@fontsource-variable/inter";
import "@fontsource-variable/jetbrains-mono";
import "./workbench.css";

function request(method, params) {
  return invoke("go_request", { method, params });
}

function endpoint(address, port) {
  return address.includes(":") ? `[${address}]:${port}` : `${address}:${port}`;
}

function memory(bytes) {
  if (!bytes) return "—";
  const gib = bytes / 1073741824;
  return gib >= 1 ? `${gib.toFixed(1)} GiB` : `${Math.round(bytes / 1048576)} MiB`;
}

function useSnapshot() {
  const [state, setState] = useState({ ports: null, metrics: [], error: "" });
  useEffect(() => {
    let active = true;
    let timer;
    async function update() {
      const results = await Promise.allSettled([request("ports"), request("metrics")]);
      if (!active) return;
      const [ports, ram] = results;
      if (ports.status === "rejected") {
        setState(previous => ({ ...previous, error: String(ports.reason) }));
      } else {
        setState({
          ports: ports.value,
          metrics: ram.status === "fulfilled" ? ram.value : [],
          error: ports.value.error ?? "",
        });
      }
      timer = setTimeout(update, 2500);
    }
    update();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, []);
  return state;
}

function Ports({ snapshot, onInspect, onSweep }) {
  const [query, setQuery] = useState("");
  const [group, setGroup] = useState(() => initialPreference("groups", false, "nest"));
  const [savedFilters, setSavedFilters] = useState(() => initialPreference("filters", [], "filters"));
  useEffect(() => { writePreference("groups", group); }, [group]);
  useEffect(() => { writePreference("filters", savedFilters); }, [savedFilters]);
  const [exportMessage, setExportMessage] = useState("");
  async function exportPorts(format) {
    try {
      setExportMessage(await request("exportSnapshot", { format }));
    } catch (err) {
      setExportMessage(String(err));
    }
  }
  const byFamily = group ? new Map() : null;
  const rows = (snapshot?.listeners ?? []).filter(row => {
    const text = `${endpoint(row.address, row.port)} ${row.owner?.name ?? ""} ${row.owner?.directory ?? ""} ${row.pid}`;
    return text.toLowerCase().includes(query.trim().toLowerCase());
  });
  for (const row of rows) {
    if (!byFamily) break;
    const key = row.owner?.family || row.pid || endpoint(row.address, row.port);
    if (!byFamily.has(key)) byFamily.set(key, []);
    byFamily.get(key).push(row);
  }

  function listenerRow(row) {
    return <tr key={`${endpoint(row.address, row.port)}/${row.pid}`}>
      <td className="mono"><strong>:{row.port}</strong></td>
      <td className="mono address">{row.address}</td>
      <td><strong>{row.owner?.name || "Unknown process"}</strong>
        {row.owner?.directory && <div className="path" title={row.owner.directory}>{row.owner.directory}</div>}
      </td>
      <td className="mono">{row.pid || "—"}</td>
      <td>{memory(row.owner?.memory)}</td>
      <td><button disabled={!row.owner?.startedAt} onClick={() => onInspect(row.owner)}>Inspect</button></td>
    </tr>;
  }
  return <>
    <div className="section-title">
      <div><h2>Listening ports</h2><p>Local TCP listeners and the processes that own them.</p></div>
      <span className="count" aria-live="polite">{rows.length} {rows.length === 1 ? "listener" : "listeners"}</span>
    </div>
    <div className="toolbar">
      <input type="search" aria-label="Filter listeners" placeholder="Filter by port, process, PID or path" value={query} list="saved-filters" onChange={event => setQuery(event.target.value)} />
      <datalist id="saved-filters">{savedFilters.map(filter => <option key={filter} value={filter} />)}</datalist>
      <button disabled={!query.trim()} onClick={() => setSavedFilters(filters => filters.includes(query.trim()) ? filters.filter(filter => filter !== query.trim()) : [...filters, query.trim()])}>
        {savedFilters.includes(query.trim()) ? "Remove saved filter" : "Save filter"}
      </button>
      <label><input type="checkbox" checked={group} onChange={event => setGroup(event.target.checked)} /> Group by process family</label>
      <button disabled={!snapshot?.at} onClick={onSweep}>Fast Kill…</button>
      <button disabled={!snapshot?.at} onClick={() => exportPorts("csv")}>Export CSV</button>
      <button disabled={!snapshot?.at} onClick={() => exportPorts("json")}>Export JSON</button>
    </div>
    {exportMessage && <p role="status" className="notice">{exportMessage}</p>}
    <div className="sheet">
      <table>
        <thead><tr><th>Port</th><th>Bind address</th><th>Process</th><th>PID</th><th>Memory</th><th><span className="sr-only">Action</span></th></tr></thead>
        <tbody>
          {byFamily ? Array.from(byFamily, ([family, members]) => <React.Fragment key={family}>
            <tr className="family"><th colSpan={6} scope="rowgroup">Family {family}</th></tr>
            {members.map(listenerRow)}
          </React.Fragment>) : rows.map(listenerRow)}
          {!rows.length && <tr><td colSpan={6} className="empty">
            {!snapshot?.at ? "Waiting for the first scan…" : query ? "No listeners match your filter." : "No TCP listeners found."}
          </td></tr>}
        </tbody>
      </table>
    </div>
  </>;
}

function History() {
  const [events, setEvents] = useState([]);
  const [kind, setKind] = useState("all");
  const [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    let timer;
    async function update() {
      try {
        const result = await request("history");
        if (active) {
          setEvents(result);
          setError("");
        }
      } catch (err) {
        if (active) setError(String(err));
      } finally {
        if (active) timer = setTimeout(update, 2500);
      }
    }
    update();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, []);
  async function clear() {
    try {
      await request("clearHistory");
      setEvents([]);
    } catch (err) {
      setError(String(err));
    }
  }
  const visible = events.filter(event => kind === "all" || event.kind === kind).reverse();
  return <>
    <div className="section-title"><div><h2>Port activity</h2><p>Socket changes recorded since PortBeacon started.</p></div><button onClick={clear} disabled={!events.length}>Clear history</button></div>
    <div className="toolbar">
      <label>Event <select value={kind} onChange={event => setKind(event.target.value)}><option value="all">All changes</option><option value="opened">Opened</option><option value="closed">Closed</option><option value="takeover">Takeover</option></select></label>
    </div>
    {error && <p className="notice" role="status">{error}</p>}
    <div className="sheet">
      <table>
        <thead><tr><th>Time</th><th>Change</th><th>Endpoint</th><th>Previous PIDs</th><th>Current PIDs</th></tr></thead>
        <tbody>{visible.map((event, index) => <tr key={`${event.at}/${event.kind}/${event.endpoint}/${index}`}>
          <td>{new Date(event.at).toLocaleTimeString()}</td><td>{event.kind}</td><td className="mono">{event.endpoint}</td>
          <td className="mono">{event.previous.join(", ") || "—"}</td><td className="mono">{event.current.join(", ") || "—"}</td>
        </tr>)}
        {!visible.length && <tr><td colSpan={5} className="empty">No matching activity.</td></tr>}</tbody>
      </table>
    </div>
  </>;
}

function ProcessDialog({ target, onClose, onFamily }) {
  const dialog = useRef(null);
  const [detail, setDetail] = useState(null);
  const [confirmStop, setConfirmStop] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    dialog.current.showModal();
    let active = true;
    request("processDetail", { pid: target.pid, startedAt: target.startedAt })
      .then(value => { if (active) setDetail(value); })
      .catch(err => { if (active) setError(String(err)); });
    return () => { active = false; };
  }, [target]);
  async function stop() {
    setStopping(true);
    setError("");
    try {
      await request("stopProcess", { pid: target.pid, startedAt: target.startedAt });
      dialog.current?.close();
    } catch (err) {
      setError(String(err));
      setConfirmStop(false);
    } finally {
      setStopping(false);
    }
  }
  return <dialog ref={dialog} onClose={onClose} aria-labelledby="process-title">
    <header><h2 id="process-title">{target.name || "Process"} <span className="count">PID {target.pid}</span></h2><form method="dialog"><button aria-label="Close process details">Close</button></form></header>
    {error && <p role="status" className="notice">{error}</p>}
    {detail ? <dl>
      <dt>Executable</dt><dd>{detail.executable || "Unavailable"}</dd>
      <dt>Working directory</dt><dd>{detail.directory || "Unavailable"}</dd>
      <dt>Parent PID</dt><dd>{detail.parent || "Unavailable"}</dd>
      <dt>Resident memory</dt><dd>{memory(detail.memory)}</dd>
      <dt>Arguments</dt><dd>{detail.arguments?.join(" ") || "Unavailable"}</dd>
    </dl> : !error && <p role="status">Reading process details…</p>}
    {detail && <div className="dialog-actions">
      {!confirmStop && <button onClick={() => onFamily(target)}>Stop family…</button>}
      {confirmStop ? <>
        <p role="status">Force stop {target.name || "this process"} (PID {target.pid})? Unsaved work in this process may be lost.</p>
        <button disabled={stopping} onClick={() => setConfirmStop(false)}>Cancel</button>
        <button className="danger" disabled={stopping} onClick={stop}>{stopping ? "Stopping…" : "Force stop process"}</button>
      </> : <button className="danger" onClick={() => setConfirmStop(true)}>Stop process…</button>}
    </div>}
  </dialog>;
}

function System({ metrics }) {
  const latest = metrics.at(-1);
  const ratio = usage => usage?.total ? 100 * usage.used / usage.total : null;
  const series = [
    { label: "CPU", values: metrics.map(sample => sample.cpu), current: latest?.cpu },
    { label: "Memory", values: metrics.map(sample => ratio(sample.memory)), current: ratio(latest?.memory) },
    { label: "Home volume", values: metrics.map(sample => ratio(sample.disk)), current: ratio(latest?.disk) },
  ];
  return <>
    <div className="section-title"><div><h2>System activity</h2><p>Recent host measurements, sampled every five seconds.</p></div></div>
    <div className="metrics-grid">
      {series.map(({ label, values, current }) => <article className="metric" key={label}>
        <h3>{label}</h3>
        <strong>{current == null ? "—" : `${current.toFixed(1)}%`}</strong>
        <div className="metric-chart" aria-hidden="true">
          {values.slice(-24).map((value, index) => <div key={index} style={{ height: `${value == null ? 0 : Math.max(2, Math.min(value, 100))}%` }} />)}
        </div>
      </article>)}
    </div>
  </>;
}

function App() {
  const [view, setView] = useState("ports");
  const [theme, setTheme] = useState(() => initialPreference("theme", "dark") === "light" ? "light" : "dark");
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    writePreference("theme", theme);
  }, [theme]);
  const [process, setProcess] = useState(null);
  const [batch, setBatch] = useState(null);
  const { ports, metrics, error } = useSnapshot();
  const ram = metrics.at(-1)?.memory;
  return <div className="app-shell">
    <aside>
      <div className="brand"><img src="/portbeacon-logo.svg" alt="" /><div><strong>PortBeacon</strong><small>GO PREVIEW</small></div></div>
      <nav aria-label="Views">
        <button aria-current={view === "ports" ? "page" : undefined} onClick={() => setView("ports")}>Listening ports</button>
        <button aria-current={view === "activity" ? "page" : undefined} onClick={() => setView("activity")}>Port activity</button>
        <button aria-current={view === "system" ? "page" : undefined} onClick={() => setView("system")}>System</button>
        <button aria-current={view === "docker" ? "page" : undefined} onClick={() => setView("docker")}>Docker</button>
        <button aria-current={view === "devices" ? "page" : undefined} onClick={() => setView("devices")}>Devices</button>
        <button aria-current={view === "tools" ? "page" : undefined} onClick={() => setView("tools")}>Local tools</button>
        <button aria-current={view === "settings" ? "page" : undefined} onClick={() => setView("settings")}>Settings</button>
      </nav>
      <div className="runtime"><span className={error ? "indicator error" : "indicator"} />{error ? "Core unavailable" : ports?.at ? "Go core connected" : "Connecting to Go"}</div>
    </aside>
    <main>
      <header className="main-header">
        <div><h1>Local workspace</h1><p>{ports?.at ? `Last scan ${new Date(ports.at).toLocaleTimeString()}` : "Connecting to the local port monitor"}</p></div>
        {ram && <div className="memory"><span>HOST MEMORY</span><strong>{memory(ram.used)} <small>/ {memory(ram.total)}</small></strong></div>}
      </header>
      {error && <p className="notice" role="status">{error}</p>}
      <section aria-label={{ ports: "Listening ports", activity: "Port activity", system: "System", docker: "Docker", devices: "Devices", tools: "Local tools", settings: "Settings" }[view]}>
        {view === "ports" ? <Ports snapshot={ports} onInspect={setProcess} onSweep={() => setBatch({ process: null })} /> : view === "activity" ? <History /> : view === "system" ? <System metrics={metrics} /> : view === "docker" ? <Docker request={request} /> : view === "devices" ? <Devices request={request} /> : view === "tools" ? <Tools request={request} onInspect={setProcess} /> : <Settings theme={theme} onTheme={setTheme} />}
      </section>
    </main>
    {process && <ProcessDialog target={process} onClose={() => setProcess(null)} onFamily={target => { setProcess(null); setBatch({ process: target }); }} />}
    {batch && <StopBatch request={request} process={batch.process} onClose={() => setBatch(null)} />}
  </div>;
}

createRoot(document.getElementById("root")).render(<App />);
