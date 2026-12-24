import React, { useEffect, useRef, useState } from "react";
import { memory } from "./Overview.jsx";

function ordinal(place) {
  const last = place % 100 > 10 && place % 100 < 14 ? 0 : place % 10;
  return `${place}${["th", "st", "nd", "rd"][last] ?? "th"}`;
}

function since(time) {
  const seconds = Math.max(0, Math.round((Date.now() - new Date(time)) / 1000));
  return seconds < 60 ? `${seconds} s` : seconds < 3600 ? `${Math.floor(seconds / 60)} min` : `${Math.floor(seconds / 3600)} h ${Math.floor(seconds / 60) % 60} min`;
}

const reasons = {
  jobs: "as many jobs run as you allow",
  memory: "not enough free RAM",
  disk: "the disk is busy",
  unknown: "first run here, so it waits for a quieter moment",
};

function agents(list) {
  const counts = new Map();
  for (const { name } of list) counts.set(name, (counts.get(name) ?? 0) + 1);
  return Array.from(counts, ([name, count]) => count > 1 ? `${name} ×${count}` : name).join(", ") || "None";
}

function Queue({ data, onAct, onSettings }) {
  if (!data.on && !data.jobs.length) {
    return <div className="notice queue-off"><p>The queue for heavy commands is off, so agents start them at any time.</p><button onClick={onSettings}>Open Settings</button></div>;
  }
  const waiting = data.jobs.filter(job => !job.started);
  const rows = [...data.jobs.filter(job => job.started), ...waiting];
  return <>
    <dl className="facts" aria-label="Queue">
      <div><dt>Running</dt><dd>{rows.length - waiting.length}</dd></div>
      <div><dt>Waiting</dt><dd>{waiting.length}</dd></div>
      <div><dt>Free RAM</dt><dd>{memory(data.available)}</dd></div>
      <div><dt>Waiting for disk</dt><dd>{data.diskWait.toFixed(0)}%</dd></div>
    </dl>
    <div className="sheet"><table>
      <thead><tr><th>Job</th><th>Project</th><th>Worktree</th><th>Agent</th><th>State</th><th><span className="sr-only">Action</span></th></tr></thead>
      <tbody>
        {rows.map(job => {
          const place = waiting.indexOf(job) + 1;
          return <tr key={job.number}>
            <td><strong>{job.name}</strong></td><td>{job.project}</td><td>{job.worktree}</td><td>{job.agent || "—"}</td>
            <td>{place ? <>{ordinal(place)} in line{job.known && `, needs ${memory(job.needs)}`}<div className="hint">{since(job.came)}{reasons[job.reason] && ` · ${reasons[job.reason]}`}</div></> : `Running, ${since(job.started)}`}</td>
            <td>{place > 0 && <div className="container-actions"><button onClick={() => onAct(job, "run")}>Run now</button><button onClick={() => onAct(job, "cancel")}>Cancel</button></div>}</td>
          </tr>;
        })}
        {!rows.length && <tr><td className="empty" colSpan={6}>No heavy command runs or waits.</td></tr>}
      </tbody>
    </table></div>
  </>;
}

function StopContainers({ request, worktree, onClose }) {
  const dialog = useRef(null);
  const [left, setLeft] = useState(worktree.containers);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => { dialog.current.showModal(); }, []);
  async function stop() {
    setBusy(true);
    setError("");
    const results = await Promise.allSettled(left.map(({ id }) => request("dockerAction", { id, action: "stop" })));
    const failed = left.filter((_, index) => results[index].status === "rejected");
    setBusy(false);
    if (!failed.length) return dialog.current?.close();
    setLeft(failed);
    setError(results.filter(result => result.status === "rejected").map(result => String(result.reason)).join(" · "));
  }
  return <dialog ref={dialog} onClose={onClose} aria-labelledby="stop-containers" onCancel={event => { if (busy) event.preventDefault(); }}>
    <header><h2 id="stop-containers">Stop {left.length === 1 ? "one container" : `${left.length} containers`} of {worktree.name}?</h2></header>
    <p>They are stopped, not deleted. You can start them again on the Docker screen.</p>
    <ul className="names">{left.map(({ id, name, memory: held }) => <li key={id}>{name}<span>{memory(held || null)}</span></li>)}</ul>
    {error && <p className="notice" role="status">{error}</p>}
    <div className="dialog-actions"><button disabled={busy} onClick={() => dialog.current.close()}>Cancel</button><button className="danger" disabled={busy} onClick={stop}>{busy ? "Stopping…" : "Stop containers"}</button></div>
  </dialog>;
}

function Project({ project, onBack, onStop }) {
  return <>
    <div className="section-title"><div className="crumbs"><button onClick={onBack}>‹ Projects</button><h2>{project.name}</h2></div></div>
    <div className="sheet below"><table>
      <thead><tr><th>Worktree</th><th>Agents</th><th>Containers</th><th>Ports</th><th>RAM</th><th><span className="sr-only">Action</span></th></tr></thead>
      <tbody>{project.worktrees.map(tree => <tr key={tree.folder}>
        <td><strong>{tree.name}</strong><div className="path tail" title={tree.folder}><bdi>{tree.folder}</bdi></div>{tree.gone && <div className="hint">This folder was deleted</div>}</td>
        <td>{agents(tree.agents)}</td>
        <td className="mono">{tree.containers.length}</td>
        <td className="ports-list">{tree.ports.join(", ") || "—"}</td>
        <td className="mono">{memory(tree.memory || null)}</td>
        <td>{tree.containers.length > 0 && !tree.agents.length && <button onClick={() => onStop(tree)}>Stop containers…</button>}</td>
      </tr>)}</tbody>
    </table></div>
  </>;
}

export function Projects({ request, onSettings }) {
  const [data, setData] = useState(null);
  const [error, setError] = useState("");
  const [open, setOpen] = useState(null);
  const [stopping, setStopping] = useState(null);
  const [version, refresh] = useState(0);
  useEffect(() => {
    let active = true;
    let timer;
    async function update() {
      try {
        const value = await request("projects");
        if (active) { setData(value); setError(value.problem); }
      } catch (err) {
        if (active) setError(String(err));
      } finally {
        if (active) timer = setTimeout(update, 4000);
      }
    }
    update();
    return () => { active = false; clearTimeout(timer); };
  }, [request, version]);
  async function act(job, action) {
    try {
      await request("gateJob", { number: job.number, action });
      refresh(value => value + 1);
    } catch (err) {
      setError(String(err));
    }
  }
  const project = data?.projects.find(({ folder }) => folder === open);
  return <>
    {project ? <Project project={project} onBack={() => setOpen(null)} onStop={setStopping} /> : <>
      <div className="section-title"><div><h2>Projects</h2><p>What each project uses, and which heavy commands of its agents run or wait.</p></div></div>
      {data && <Queue data={data} onAct={act} onSettings={onSettings} />}
    </>}
    {error && <p className="notice below" role="status">{error}</p>}
    {!project && <div className="sheet below"><table>
      <thead><tr><th>Project</th><th>Agents</th><th>Worktrees</th><th>Containers</th><th>RAM</th><th><span className="sr-only">Action</span></th></tr></thead>
      <tbody>
        {data?.projects.map(item => <tr key={item.folder}>
          <td><strong>{item.name}</strong></td><td className="mono">{item.agents}</td><td className="mono">{item.worktrees.length}</td><td className="mono">{item.containers}</td>
          <td className="mono">{memory(item.memory || null)}</td>
          <td><button aria-label={`Open ${item.name}`} onClick={() => setOpen(item.folder)}>Open</button></td>
        </tr>)}
        {!data?.projects.length && <tr><td className="empty" colSpan={6}>{data ? "No project has an agent, a port or a container open." : error ? "Projects are unavailable." : "Looking for projects…"}</td></tr>}
      </tbody>
    </table></div>}
    {!project && data?.unplaced > 0 && <p>{data.unplaced === 1 ? "One more running container was" : `${data.unplaced} more running containers were`} started without Docker Compose, so the project is unknown. See the Docker screen.</p>}
    {stopping && <StopContainers request={request} worktree={stopping} onClose={() => { setStopping(null); refresh(value => value + 1); }} />}
  </>;
}
