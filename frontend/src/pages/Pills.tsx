import { useCallback, useEffect, useState } from "react";
import { api, ApiError, fmtDate, fmtNum } from "../api";
import { useApp } from "../App";
import { Modal } from "../components/Modal";
import type { Prescription } from "../types";
import { daysUntil, rxName, toInput, WEEKDAYS } from "./Prescriptions";

// Control de pastillas: cuántas tengo y cuántas tomo de cada receta vigente. Los datos viven en la
// receta (pills_stock, pills_per_day…): el servidor descuenta las tomas día a día y calcula cuándo se terminan.

type Mode = "compre" | "corregir" | "config";

/** "comp. 50 mg x 30" → 30: el tamaño de la caja, para sugerir cuánto se compró. */
const boxSize = (x: Prescription) => Number(/x\s*(\d+)/i.exec(x.presentation)?.[1] ?? 0);
const n1 = (n: number) => fmtNum(n, 1);
const tracked = (x: Prescription) => x.pills_per_day > 0 && !!x.stock_date;

export function Pills({ personId, onChange, onOpenRecetas }: { personId: string; onChange: () => void; onOpenRecetas: () => void }) {
  const [list, setList] = useState<Prescription[] | null>(null);
  const [edit, setEdit] = useState<{ x: Prescription; mode: Mode } | null>(null);

  const load = useCallback(() => { api.get<Prescription[]>(`/api/persons/${personId}/prescriptions`).then(setList); }, [personId]);
  useEffect(load, [load]);

  if (!list) return <div className="center"><div className="spinner" /></div>;
  const active = list.filter((x) => x.status !== "vencida");
  const withStock = active.filter(tracked).sort((a, b) => (a.runs_out_on || "9").localeCompare(b.runs_out_on || "9"));
  const without = active.filter((x) => !tracked(x));
  const perDay = withStock.reduce((a, x) => a + x.pills_per_day, 0);
  const alerts = withStock.filter((x) => x.stock_due).length;

  return (
    <div className="stack">
      <div className="tiles">
        <div className="tile"><div className="k">Medicamentos con control</div><div className="v">{withStock.length}</div><div className="d">de {active.length} recetas vigentes</div></div>
        <div className="tile"><div className="k">Pastillas por día</div><div className="v">{n1(perDay)}</div><div className="d">entre todos los medicamentos</div></div>
        <div className="tile"><div className="k">Por terminarse</div><div className="v" style={alerts ? { color: "var(--danger)" } : {}}>{alerts}</div><div className="d">{alerts ? "hay que comprar" : "todo en orden"}</div></div>
      </div>

      {active.length === 0 && (
        <div className="card empty">
          No hay recetas vigentes. El control de pastillas usa las recetas: cargá una y después indicá cuántas pastillas tenés.
          <div style={{ marginTop: 10 }}><button className="primary" onClick={onOpenRecetas}>＋ Cargar receta</button></div>
        </div>
      )}

      <div className="pill-grid">
        {withStock.map((x) => {
          const days = x.runs_out_on ? daysUntil(x.runs_out_on) : 0;
          const out = days <= 0;
          const tone = out ? "var(--danger)" : x.stock_due ? "var(--warn)" : "var(--ok)";
          return (
            <div key={x.id} className="card pill-card" style={{ borderColor: x.stock_due ? tone : undefined }}>
              <div className="spread" style={{ alignItems: "baseline" }}>
                <h3>💊 {rxName(x)}</h3>
                {x.dose && <span className="muted small">{x.dose}</span>}
              </div>
              <div className="pill-nums">
                <div><div className="big">{n1(x.pills_left)}</div><div className="muted small">tengo</div></div>
                <div><div className="big">{n1(x.pills_per_day)}</div><div className="muted small">tomo por día{x.weekdays.length ? ` (${WEEKDAYS.filter(([d]) => x.weekdays.includes(d)).map(([, l]) => l).join(" ")})` : ""}</div></div>
                <div><div className="big" style={{ color: tone }}>{out ? "0" : days}</div><div className="muted small">días</div></div>
              </div>
              <div className="pill-bar" aria-hidden><span style={{ width: `${Math.max(3, Math.min(100, (days / 30) * 100))}%`, background: tone }} /></div>
              <div className="small" style={{ color: x.stock_due ? tone : undefined, fontWeight: x.stock_due ? 600 : 400 }}>
                {out ? `Se terminaron el ${fmtDate(x.runs_out_on)}` : `Alcanzan hasta el ${fmtDate(addDay(x.runs_out_on, -1))}`}
                {x.stock_alert_on && !out && ` · aviso el ${fmtDate(x.stock_alert_on)}`}
              </div>
              <div className="muted small">Contadas el {fmtDate(x.stock_date)}{x.alarms.length ? ` · ⏰ ${x.alarms.join(", ")}` : ""}</div>
              <div className="row">
                <button className="primary" onClick={() => setEdit({ x, mode: "compre" })}>＋ Compré</button>
                <button onClick={() => setEdit({ x, mode: "corregir" })}>✎ Corregir</button>
                <button className="ghost" onClick={() => setEdit({ x, mode: "config" })}>⚙</button>
              </div>
            </div>
          );
        })}
      </div>

      {without.length > 0 && (
        <div className="card">
          <h2>Sin control de pastillas</h2>
          <p className="muted small" style={{ marginTop: -6 }}>Indicá cuántas tenés y cuántas tomás para saber cuándo se terminan y recibir el aviso.</p>
          <div className="stack" style={{ gap: 8 }}>
            {without.map((x) => (
              <div key={x.id} className="spread">
                <span><b>{rxName(x)}</b> <span className="muted small">{[x.presentation, x.dose].filter(Boolean).join(" · ")}</span></span>
                <button onClick={() => setEdit({ x, mode: "config" })}>Empezar a controlar</button>
              </div>
            ))}
          </div>
        </div>
      )}

      {edit && <PillDialog personId={personId} x={edit.x} mode={edit.mode} onClose={() => setEdit(null)} onDone={() => { setEdit(null); load(); onChange(); }} />}
    </div>
  );
}

const addDay = (iso: string, n: number) => {
  const d = new Date(iso + "T12:00:00");
  d.setDate(d.getDate() + n);
  return d.toISOString().slice(0, 10);
};
const num = (s: string) => Number(s.trim().replace(",", "."));

function PillDialog({ personId, x, mode, onClose, onDone }: { personId: string; x: Prescription; mode: Mode; onClose: () => void; onDone: () => void }) {
  const { toast } = useApp();
  const has = tracked(x);
  const [amount, setAmount] = useState(mode === "compre" ? String(boxSize(x) || "") : has ? n1(x.pills_left) : "");
  const [perDay, setPerDay] = useState(x.pills_per_day > 0 ? n1(x.pills_per_day) : String(Math.max(1, x.alarms.length)));
  const [alertDays, setAlertDays] = useState(String(x.stock_alert_days || 5));
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const a = num(amount), pd = num(perDay), ad = Number(alertDays);
  const total = mode === "compre" ? (has ? x.pills_left : 0) + (a || 0) : a || 0;

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!Number.isFinite(a) || a < 0 || amount.trim() === "") return setError("Indicá una cantidad válida");
    if (!(pd > 0)) return setError("Indicá cuántas tomás por día");
    setBusy(true);
    try {
      await api.put(`/api/persons/${personId}/prescriptions/${x.id}`, { ...toInput(x), pills_stock: total, stock_counted: true, pills_per_day: pd, stock_alert_days: Number.isFinite(ad) ? ad : 5 });
      toast(mode === "compre" ? `Sumadas ${n1(a)} pastillas` : "Control actualizado");
      onDone();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "No se pudo guardar");
    } finally {
      setBusy(false);
    }
  };

  const title = mode === "compre" ? `Compré ${rxName(x)}` : mode === "corregir" ? `Corregir ${rxName(x)}` : `Control de ${rxName(x)}`;
  return (
    <Modal title={title} onClose={onClose}>
      <form onSubmit={save} className="stack">
        <div className="form">
          <label>{mode === "compre" ? "¿Cuántas pastillas compraste?" : "¿Cuántas pastillas tenés ahora?"}
            <input inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} autoFocus placeholder={boxSize(x) ? String(boxSize(x)) : "30"} />
          </label>
          {mode !== "compre" && <label>¿Cuántas tomás por día?<input inputMode="decimal" value={perDay} onChange={(e) => setPerDay(e.target.value)} /></label>}
          {mode === "config" && <label>Avisarme días antes de que se terminen<input type="number" min={0} max={120} value={alertDays} onChange={(e) => setAlertDays(e.target.value)} /></label>}
        </div>
        {pd > 0 && total > 0 && (
          <div className="notice small">
            {mode === "compre" && has && <>Tenías {n1(x.pills_left)} + {n1(a || 0)} = <b>{n1(total)}</b> pastillas. </>}
            Alcanzan para unos <b>{Math.floor(total / pd)}</b> días de toma.
          </div>
        )}
        {error && <div className="error" role="alert">{error}</div>}
        <div className="row"><button className="primary" disabled={busy}>{busy ? "Guardando…" : "Guardar"}</button><button type="button" onClick={onClose}>Cancelar</button></div>
      </form>
    </Modal>
  );
}
