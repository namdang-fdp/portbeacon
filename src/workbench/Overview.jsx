import { CpuIcon, MemoryIcon, BranchIcon, PortsIcon } from "../icons";

export function memory(bytes) {
  if (bytes == null) return "—";
  const gib = bytes / 1073741824;
  return gib >= 1 ? `${gib.toFixed(1)} GiB` : `${Math.round(bytes / 1048576)} MiB`;
}

function CpuChart({ metrics }) {
  const samples = metrics.slice(-24);
  const peak = Math.max(10, ...samples.map(sample => sample.cpu ?? 0));
  return <svg className="spark" viewBox="0 0 240 54" preserveAspectRatio="none" aria-hidden="true">
    {samples.map(({ cpu }, i) => {
      if (cpu == null) return null;
      const x = 237 - (samples.length - i - 1) * 10;
      const y = 50 - cpu / peak * 46;
      const previous = samples[i - 1]?.cpu;
      return <g key={i}>
        {previous != null && <line x1={x - 10} y1={50 - previous / peak * 46} x2={x} y2={y} />}
        {(previous == null || i === samples.length - 1) && <circle cx={x} cy={y} r="2.6" />}
      </g>;
    })}
  </svg>;
}

export function Overview({ metrics, listeners = [] }) {
  const { cpu, memory: ram } = metrics.at(-1) ?? {};
  const percent = ram?.total ? 100 * ram.used / ram.total : null;
  const owners = new Map();
  const addresses = new Map();
  for (const { pid, owner, address } of listeners) {
    if (pid && owner?.memory) owners.set(pid, owner);
    addresses.set(address, (addresses.get(address) ?? 0) + 1);
  }
  const ranked = [...owners].sort((a, b) => b[1].memory - a[1].memory).slice(0, 5);
  return <aside aria-label="Host overview">
    <article className="cpu">
      <h3><CpuIcon />CPU usage</h3>
      <strong>{cpu == null ? "—" : `${cpu.toFixed(1)}%`}</strong>
      <CpuChart metrics={metrics} />
    </article>
    <article className="ram">
      <h3><MemoryIcon />Host memory</h3>
      <strong>{percent == null ? "—" : `${percent.toFixed(1)}%`}</strong>
      <div className="meter"><div style={{ width: `${percent ?? 0}%` }} /></div>
      <small>{memory(ram?.used)} / {memory(ram?.total)}</small>
    </article>
    <article className="ranking">
      <h3><BranchIcon />Top listeners by RAM</h3>
      {ranked.map(([pid, owner]) => <div key={pid}>
        <div className="stat"><b>{owner.name}</b><small>{pid}</small><span>{memory(owner.memory)}</span></div>
        <div className="meter"><div style={{ width: `${100 * owner.memory / ranked[0][1].memory}%` }} /></div>
      </div>)}
      {!ranked.length && <p>No process memory data.</p>}
    </article>
    <article className="bindings">
      <h3><PortsIcon />Bind addresses</h3>
      {[...addresses].sort((a, b) => b[1] - a[1]).map(([address, count]) =>
        <div className="stat" key={address}>{address}<span>{count}</span></div>)}
      {!addresses.size && <p>No listeners.</p>}
    </article>
  </aside>;
}
