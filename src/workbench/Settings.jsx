import React, { useEffect, useState } from "react";
import { disable, enable, isEnabled } from "@tauri-apps/plugin-autostart";

export function Settings({ theme, onTheme, queue }) {
  const [autostart, setAutostart] = useState(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    isEnabled().then(value => { if (active) setAutostart(value); })
      .catch(err => { if (active) setError(String(err)); });
    return () => { active = false; };
  }, []);

  async function changeAutostart(next) {
    setPending(true);
    setError("");
    try {
      await (next ? enable() : disable());
      setAutostart(await isEnabled());
    } catch (err) {
      setError(String(err));
    } finally {
      setPending(false);
    }
  }

  return <>
    <div className="section-title"><div><h2>Settings</h2><p>Appearance and native desktop preferences.</p></div></div>
    <div className="settings-list sheet">
      <label className="setting"><span><strong>Appearance</strong><small>Apply a light or dark interface.</small></span>
        <select value={theme} onChange={event => onTheme(event.target.value)}><option value="dark">Dark</option><option value="light">Light</option></select>
      </label>
      <label className="setting"><span><strong>Start at login</strong><small>Managed by the operating system.</small></span>
        <input type="checkbox" checked={autostart === true} disabled={autostart === null || pending} onChange={event => changeAutostart(event.target.checked)} />
      </label>
    </div>
    {error && <p className="notice" role="status">{error}</p>}
    {queue}
  </>;
}
