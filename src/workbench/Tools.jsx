import React, { Fragment, useEffect, useState } from "react";
import { memory } from "./Overview.jsx";

function Memory({ of, estimated }) {
  return <td className="mono">{estimated && "about "}{memory(of.memory || null)}
    {of.swap >= 1048576 && <div className="path">{memory(of.swap)} in swap</div>}
  </td>;
}

export function Tools({ request, onInspect }) {
  const [data, setData] = useState([]);
  const [version, refresh] = useState(0);
  const [problem, setProblem] = useState("");
  const [model, setModel] = useState(null);
  const [open, setOpen] = useState([]);
  useEffect(() => {
    let active = true;
    Promise.allSettled([request("aiTools"), request("runtimes")]).then(results => {
      if (!active) return;
      setData(results.map(result => result.status === "fulfilled" ? result.value : []));
      setProblem(results.filter(result => result.status === "rejected").map(result => String(result.reason)).join(" · "));
    });
    return () => { active = false; };
  }, [request, version]);
  async function unload(event) {
    event.preventDefault();
    try {
      await request("ollamaUnload", { model });
      setModel(null);
      refresh(value => value + 1);
    } catch (err) {
      setProblem(String(err));
    }
  }
  const [ai = [], runtime = []] = data;
  return <>
    <div className="section-title"><div><h2>Local tools</h2><p>AI tools and what they started, Ollama models and JVM build daemons.</p></div><button onClick={() => refresh(value => value + 1)}>Refresh</button></div>
    {problem && <p className="notice" role="status">{problem}</p>}
    <article className="device-group">
      <h3>AI tools</h3>
      <div className="sheet"><table><thead><tr><th>Tool</th><th>PID</th><th>Memory with swap</th><th>Action</th></tr></thead><tbody>
        {ai.map(tool => {
          const expanded = open.includes(tool.pid);
          const started = tool.parts.length - 1;
          return <Fragment key={tool.pid}>
            <tr><td><strong>{tool.name}</strong>{tool.directory && <div className="path tail" title={tool.directory}><bdi>{tool.directory}</bdi></div>}</td>
              <td className="mono">{tool.pid}</td>
              <Memory of={tool} estimated={tool.estimated} />
              <td><div className="container-actions">
                {started > 0 && <button aria-expanded={expanded} onClick={() => setOpen(pids => expanded ? pids.filter(pid => pid !== tool.pid) : [...pids, tool.pid])}>{expanded ? "Hide" : "Show"} {started} {started === 1 ? "program" : "programs"}</button>}
                <button disabled={!tool.startedAt} onClick={() => onInspect(tool)}>Inspect</button>
              </div></td></tr>
            {expanded && tool.parts.map(part => <tr className="part" key={part.pid}>
              <td>{part.pid === tool.pid ? `${part.name} itself` : part.name}{part.command && part.command !== part.name && <div className="path tail" title={part.command}><bdi>{part.command}</bdi></div>}</td>
              <td className="mono">{part.pid}</td>
              <Memory of={part} estimated={tool.estimated} />
              <td>{part.pid !== tool.pid && <button disabled={!part.startedAt} onClick={() => onInspect(part)}>Inspect</button>}</td>
            </tr>)}
          </Fragment>;
        })}
        {!ai.length && <tr><td className="empty" colSpan={4}>{data.length ? "No matching process names." : "Scanning…"}</td></tr>}
      </tbody></table></div>
    </article>
    <article className="device-group">
      <h3>Local runtimes</h3>
      {model && <form className="notice" onSubmit={unload}><p>Unload {model} from Ollama?</p><div className="toolbar"><button type="submit">Unload</button><button type="button" onClick={() => setModel(null)}>Cancel</button></div></form>}
      <div className="sheet"><table><thead><tr><th>Runtime</th><th>State</th><th>Action</th></tr></thead><tbody>
        {runtime.map(item => <tr key={item.model || item.target?.pid}><td>{item.name}<div className="path">{item.kind}</div></td><td>{item.status}</td>
          <td>{item.target ? <button disabled={!item.target.startedAt} onClick={() => onInspect(item.target)}>Inspect</button> : item.status === "loaded" ? <button onClick={() => setModel(item.model)}>Unload…</button> : "—"}</td></tr>)}
        {!runtime.length && <tr><td className="empty" colSpan={3}>{data.length ? "No supported runtimes found." : "Scanning…"}</td></tr>}
      </tbody></table></div>
    </article>
  </>;
}
