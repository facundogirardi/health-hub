import { useCallback, useEffect, useState } from "react";
import { api, ApiError, fmtNum } from "../api";
import { useApp } from "../App";
import type { Dose, Prescription } from "../types";
import { isOTC, rxName, tracked } from "../pages/Prescriptions";

type Rx = Prescription & { person_name?: string };

/**
 * Tomas de hoy con un botón «Tomé» por toma: cada toma descuenta sus pastillas del stock.
 * Sin personId muestra las de todas las personas del usuario.
 */
export function TodayDoses({ personId, onChange }: { personId?: string; onChange?: () => void }) {
  const { toast } = useApp();
  const [list, setList] = useState<Rx[] | null>(null);
  const [busy, setBusy] = useState("");
  const load = useCallback(() => {
    api.get<Rx[]>(personId ? `/api/persons/${personId}/prescriptions` : "/api/prescriptions").then(setList).catch(() => setList([]));
  }, [personId]);
  useEffect(load, [load]);

  const rxs = (list ?? []).filter((x) => x.doses_today?.length);
  if (!rxs.length) return null;
  const many = new Set(rxs.map((x) => x.person_id)).size > 1;
  const pending = rxs.reduce((a, x) => a + x.doses_today.filter((d) => !d.taken).length, 0);

  const toggle = async (x: Rx, d: Dose) => {
    if (d.taken && !confirm(`¿Deshacer la toma${d.time ? ` de las ${d.time}` : ""} de ${rxName(x)}? Las pastillas vuelven al stock.`)) return;
    setBusy(x.id + d.time);
    try {
      const url = `/api/persons/${x.person_id}/prescriptions/${x.id}/intakes`;
      if (d.taken) await api.del(`${url}/${d.intake_id}`);
      else await api.post(url, { time: d.time });
      toast(d.taken ? "Toma deshecha" : `Toma registrada: ${rxName(x)}`);
      load();
      onChange?.();
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "No se pudo guardar");
    } finally {
      setBusy("");
    }
  };

  return (
    <div className="card">
      <div className="spread">
        <h2 style={{ margin: 0 }}>💊 Tomas de hoy</h2>
        <span className="muted small">{pending ? `Faltan ${pending}` : "✔ Todas tomadas"}</span>
      </div>
      <div className="stack" style={{ gap: 12, marginTop: 12 }}>
        {rxs.map((x) => (
          <div key={x.id} className="spread">
            <span>
              <b>{isOTC(x) ? "🛒 " : ""}{rxName(x)}</b>
              <span className="muted small">
                {[many && x.person_name, x.dose, tracked(x) && `quedan ${fmtNum(x.pills_left, 1)}`].filter(Boolean).map((t) => ` · ${t}`).join("")}
              </span>
            </span>
            <span className="row">
              {x.doses_today.map((d) => (
                <button
                  key={d.time}
                  className={d.taken ? "" : "primary"}
                  style={d.taken ? { color: "var(--ok)" } : undefined}
                  disabled={busy === x.id + d.time}
                  onClick={() => toggle(x, d)}
                  title={d.taken ? `Tomada${d.by ? ` (marcó ${d.by})` : ""}. Tocá para deshacer.` : "Marcar como tomada"}
                >
                  {d.taken ? "✔ " : "Tomé "}{d.time || (d.taken ? "Tomada" : "")}
                </button>
              ))}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}
