import { ChevronIcon } from "../icons";
import { useT } from "../i18n";
import { mb } from "../types";
import type { KillGroup } from "../types";

export function FastKill({
  groups,
  busy,
  onKill,
}: {
  groups: KillGroup[];
  busy: string | null;
  onKill: (g: KillGroup) => void;
}) {
  const t = useT();
  if (groups.length === 0) return null;

  return (
    <details className="fastkill">
      <summary className="fastkill__toggle">
        <ChevronIcon />
        {t("fastkill.label")}
      </summary>
      <div className="fastkill__groups">
        {groups.map((g) => {
          const id = `fast:${g.kind}:${g.name}`;
          return (
            <button
              key={id}
              className={g.warning ? "chip chip--warn" : "chip"}
              disabled={busy === id}
              aria-busy={busy === id}
              onClick={() => onKill(g)}
              title={
                g.warning
                  ? t(g.warning)
                  : g.kind === "runtime"
                    ? t("fastkill.titleRuntime", {
                        name: g.name,
                        names: [...new Set(g.procs.map((p) => p.name))].join(", "),
                      })
                    : t("fastkill.titleName", {
                        n: g.procs.length,
                        name: g.name,
                      })
              }
            >
              <span className="chip__verb">
                {t("fastkill.kill", { n: g.procs.length })}
              </span>
              {g.warning && (
                <span className="chip__warn" aria-hidden="true">
                  ⚠
                </span>
              )}
              <span className="chip__name">{g.name}</span>
              {g.kind === "runtime" && (
                <span className="chip__kind">{t("fastkill.runtime")}</span>
              )}
              <span className="chip__mem">{mb(g.memory)}</span>
            </button>
          );
        })}
      </div>
    </details>
  );
}
