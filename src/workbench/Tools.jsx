import React, { useEffect, useState } from "react";

export function Tools({ request, onInspect }) {
  const [data, setData] = useState([]);
  const [version, refresh] = useState(0);
  const [problem, setProblem] = useState("");
  const [model, setModel] = useState(null);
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
    <div className="section-title"><div><h2>Local tools</h2><p>Detected AI processes, Ollama models and JVM build daemons.</p></div><button onClick={() => refresh(value => value + 1)}>Refresh</button></div>
    {problem && <p className="notice" role="status">{problem}</p>}
    <article className="device-group">
      <h3>AI processes</h3>
      <div className="sheet"><table><thead><tr><th>Tool</th><th>PID</th><th>Action</th></tr></thead><tbody>
        {ai.map(tool => <tr key={tool.pid}><td>{tool.name}</td><td className="mono">{tool.pid}</td><td><button disabled={!tool.startedAt} onClick={() => onInspect(tool)}>Inspect</button></td></tr>)}
        {!ai.length && <tr><td className="empty" colSpan={3}>{data.length ? "No matching process names." : "Scanning…"}</td></tr>}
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
