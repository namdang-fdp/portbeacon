import React, { useEffect, useRef, useState } from "react";
import { Logs } from "./Logs.jsx";

export function Devices({ request }) {
  const [groups, setGroups] = useState(null);
  const [version, setVersion] = useState(0);
  const [target, setTarget] = useState(null);
  const [logSource, setLogSource] = useState(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const dialog = useRef(null);

  useEffect(() => {
    let active = true;
    Promise.allSettled([request("androidDevices"), request("iosDevices")]).then(results => {
      if (!active) return;
      setGroups(results.map((result, index) => result.status === "fulfilled" ? result.value : {
        id: index === 0 ? "android" : "ios", devices: [], error: String(result.reason),
      }));
    });
    return () => { active = false; };
  }, [request, version]);

  useEffect(() => {
    if (target) dialog.current.showModal();
  }, [target]);

  async function submit() {
    setSaving(true);
    setError("");
    try {
      await request("deviceAction", { id: target.device.id, group: target.group, name: target.device.name, state: target.device.state, action: target.action });
      dialog.current.close();
      setVersion(value => value + 1);
    } catch (err) {
      setError(String(err));
    } finally {
      setSaving(false);
    }
  }

  return <>
    <div className="section-title"><div><h2>Devices</h2><p>Android emulators and iOS simulators from your installed SDKs.</p></div><button onClick={() => setVersion(value => value + 1)}>Refresh</button></div>
    {!groups && <p role="status">Looking for local devices…</p>}
    {groups?.map(group => <article className="device-group" key={group.id}>
      <h3>{group.id === "android" ? "Android emulators" : "iOS simulators"}</h3>
      {group.error && <p role="status" className="notice">{group.error}</p>}
      {group.devices.length > 0 && <div className="sheet"><table>
        <thead><tr><th>Device</th><th>Runtime</th><th>State</th><th>Action</th></tr></thead>
        <tbody>{group.devices.map(device => {
          const action = ["booted", "running"].includes(device.state) ? "stop" : "start";
          return <tr key={device.id}><td>{device.name}</td><td>{device.group}</td><td>{device.state}</td>
            <td><div className="container-actions">
              {(action === "stop" ? ["stop", "restart", "reset"] : ["start", "reset"]).map(item =>
                <button key={item} disabled={device.state === "unknown"} onClick={() => { setTarget({ device, action: item, group: group.id }); setError(""); }}>{item}</button>
              )}
              {action === "stop" && <button onClick={() => setLogSource({ id: device.id, name: device.name, group: group.id })}>Logs</button>}
            </div></td></tr>;
        })}</tbody>
      </table></div>}
      {!group.devices.length && !group.error && <p>No devices found.</p>}
    </article>)}
    {target && <dialog ref={dialog} onClose={() => setTarget(null)} aria-labelledby="device-confirm" onCancel={event => { if (saving) event.preventDefault(); }}>
      <h2 id="device-confirm">Confirm device action</h2>
      <p>{target.action} <strong>{target.device.name}</strong>?</p>
      {target.action === "reset" && <p className="notice">This erases the selected device’s app data and settings.</p>}
      {error && <p className="notice" role="status">{error}</p>}
      <div className="dialog-actions"><button disabled={saving} onClick={() => dialog.current.close()}>Cancel</button><button disabled={saving} onClick={submit}>{saving ? "Working…" : target.action}</button></div>
    </dialog>}
    {logSource && <Logs request={request} source={logSource} onClose={() => setLogSource(null)} />}
  </>;
}
