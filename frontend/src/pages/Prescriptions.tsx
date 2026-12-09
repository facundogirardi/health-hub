import { useCallback, useEffect, useState } from "react";
import { api, ApiError, CATEGORY_LABELS, fmtDate, fmtNum, today } from "../api";
import { useApp } from "../App";
import { Modal } from "../components/Modal";
import type { Doc, Prescription } from "../types";
import { DocViewer } from "./Documents";
import { DateInput } from "../components/DateInput";

type Draft = Omit<Prescription, "id" | "person_id" | "created_at" | "status" | "remind_on" | "remind_due" | "stock_date" | "pills_left" | "runs_out_on" | "stock_alert_on" | "stock_due"> & { id?: string; pills_left?: number };

export const WEEKDAYS: [number, string][] = [[1, "Lu"], [2, "Ma"], [3, "Mi"], [4, "Ju"], [5, "Vi"], [6, "Sá"], [7, "Do"]];

const addDays = (iso: string, n: number) => {
  const d = new Date(iso + "T12:00:00");
  d.setDate(d.getDate() + n);
  return d.toISOString().slice(0, 10);
};

export const daysUntil = (iso: string) => Math.round((new Date(iso + "T12:00:00").getTime() - new Date(today() + "T12:00:00").getTime()) / 86400000);

// En Argentina una receta común vale 30 días desde la fecha de emisión.
const blank = (): Draft => ({
  medication: "", drug: "", presentation: "", dose: "", instructions: "", quantity: "", professional: "",
  valid_from: today(), valid_to: addDays(today(), 29), chronic: false, alarms: [], weekdays: [],
  remind_days: 7, remind_ref: "hasta", notes: "", document_ids: [],
  pills_stock: 0, pills_per_day: 0, stock_alert_days: 5,
});

// Lo que acepta la API al crear o modificar (rechaza campos desconocidos como status o person_id).
const INPUT_KEYS = ["medication", "drug", "presentation", "dose", "instructions", "quantity", "professional", "valid_from", "valid_to", "chronic", "alarms", "weekdays", "remind_days", "remind_ref", "notes", "document_ids", "pills_stock", "pills_per_day", "stock_alert_days"] as const;
export const toInput = (x: Partial<Prescription>) => Object.fromEntries(INPUT_KEYS.filter((k) => x[k] !== undefined).map((k) => [k, x[k]]));

const pills = (n: number) => `${fmtNum(n, 1)} pastilla${n === 1 ? "" : "s"}`;

/** Texto del stock de pastillas: cuántas quedan y cuándo se terminan (aparte del aviso de receta). */
export function stockText(x: Prescription) {
  if (!x.runs_out_on || x.status === "vencida") return "";
  const n = daysUntil(x.runs_out_on);
  if (n <= 0) return `Se terminaron las pastillas (${fmtDate(x.runs_out_on)}). Cargá las que compraste.`;
  const when = `se terminan el ${fmtDate(x.runs_out_on)} (en ${n} día${n === 1 ? "" : "s"})`;
  return x.stock_due ? `Quedan ${pills(x.pills_left)}: ${when}. Comprá más.` : `Quedan ${pills(x.pills_left)}, ${when}`;
}

export const rxName = (x: Pick<Prescription, "medication" | "drug">) => x.medication || x.drug;

/** Texto corto del aviso para pedir otra receta. */
export function remindText(x: Prescription) {
  if (!x.remind_on || x.status === "vencida") return "";
  const n = daysUntil(x.remind_on);
  if (x.remind_due) return x.remind_ref === "desde" ? `Pedí la receta: empieza a valer el ${fmtDate(x.valid_from)}` : `Pedí otra receta: vence el ${fmtDate(x.valid_to)}`;
  return `Aviso para pedir otra receta el ${fmtDate(x.remind_on)}${n <= 30 ? ` (en ${n} día${n === 1 ? "" : "s"})` : ""}`;
}

const STATUS: Record<Prescription["status"], [string, string]> = {
  vigente: ["Vigente", "var(--ok)"], futura: ["Todavía no vigente", "var(--warn)"], vencida: ["Vencida", "var(--text-secondary)"],
};

export function Prescriptions({ personId, onChange, startNew }: { personId: string; onChange: () => void; startNew?: boolean }) {
  const { toast } = useApp();
  const [list, setList] = useState<Prescription[] | null>(null);
  const [docs, setDocs] = useState<Doc[]>([]);
  const [edit, setEdit] = useState<Draft | null>(startNew ? blank() : null);
  const [showOld, setShowOld] = useState(false);
  const [view, setView] = useState<Doc | null>(null);

  const load = useCallback(async () => {
    const [x, d] = await Promise.all([api.get<Prescription[]>(`/api/persons/${personId}/prescriptions`), api.get<Doc[]>(`/api/persons/${personId}/documents`)]);
    setList(x);
    setDocs(d);
  }, [personId]);
  useEffect(() => { load(); }, [load]);

  const remove = async (x: Prescription) => {
    if (!confirm(`¿Borrar la receta de ${rxName(x)}?`)) return;
    await api.del(`/api/persons/${personId}/prescriptions/${x.id}`);
    toast("Receta borrada");
    load();
    onChange();
  };

  // Renovar: copia la receta con la vigencia siguiente (mismo largo, empezando el día después).
  const renew = (x: Prescription) => {
    const { id: _id, person_id: _p, created_at: _c, status: _s, remind_on: _r, remind_due: _d, stock_date: _sd, runs_out_on: _ro, stock_alert_on: _sa, stock_due: _du, ...rest } = x;
    const len = daysUntil(x.valid_to) - daysUntil(x.valid_from);
    const from = x.valid_to < today() ? today() : addDays(x.valid_to, 1);
    setEdit({ ...rest, valid_from: from, valid_to: addDays(from, len), document_ids: [] });
  };

  // Compró otra caja: se carga cuántas hay ahora y desde hoy se descuentan las tomas.
  const restock = async (x: Prescription) => {
    const v = prompt(`¿Cuántas pastillas de ${rxName(x)} tenés ahora?`, x.pills_per_day > 0 ? fmtNum(x.pills_left, 1) : "");
    if (v === null) return;
    const n = Number(v.replace(",", "."));
    if (!Number.isFinite(n) || n < 0) return toast("Cantidad inválida");
    await api.put(`/api/persons/${personId}/prescriptions/${x.id}`, { ...toInput(x), pills_stock: n, stock_counted: true, pills_per_day: x.pills_per_day || Math.max(1, x.alarms.length), stock_alert_days: x.stock_alert_days || 5 });
    toast("Stock actualizado");
    load();
    onChange();
  };

  if (!list) return <div className="center"><div className="spinner" /></div>;
  const current = list.filter((x) => x.status !== "vencida").sort((a, b) => Number(b.stock_due || b.remind_due) - Number(a.stock_due || a.remind_due) || a.valid_to.localeCompare(b.valid_to));
  const old = list.filter((x) => x.status === "vencida");
  const docById = new Map(docs.map((d) => [d.id, d]));

  const card = (x: Prescription) => {
    const [label, color] = STATUS[x.status];
    const rt = remindText(x);
    const st = stockText(x);
    return (
      <li key={x.id} className="rx" style={x.remind_due || x.stock_due ? { borderColor: "var(--warn)" } : {}}>
        <div>
          <div className="spread" style={{ alignItems: "baseline" }}>
            <h3>{rxName(x)}{x.medication && x.drug && <span className="muted" style={{ fontWeight: 400 }}> · {x.drug}</span>}</h3>
            <span className="chip" style={{ color, borderColor: color }}>{label}{x.chronic && " · crónica"}</span>
          </div>
          <div className="small muted">{[x.presentation, x.dose, x.quantity && `Cantidad: ${x.quantity}`, x.professional].filter(Boolean).join(" · ")}</div>
          {x.instructions && <div className="small" style={{ marginTop: 6, whiteSpace: "pre-wrap" }}><b>Cómo tomarla:</b> {x.instructions}</div>}
          <div className="small" style={{ marginTop: 6 }}><b>Vigencia:</b> {fmtDate(x.valid_from)} al {fmtDate(x.valid_to)}</div>
          {rt && <div className="small" style={{ marginTop: 4, color: x.remind_due ? "var(--warn)" : undefined, fontWeight: x.remind_due ? 600 : 400 }}>🔔 {rt}</div>}
          {st && <div className="small" style={{ marginTop: 4, color: x.stock_due ? "var(--danger)" : undefined, fontWeight: x.stock_due ? 600 : 400 }}>💊 {st}</div>}
          <div className="chips" style={{ marginTop: 8 }}>
            {x.alarms.map((a) => <span className="chip" key={a}>⏰ {a}</span>)}
            {x.alarms.length > 0 && x.weekdays.length > 0 && <span className="chip">{WEEKDAYS.filter(([d]) => x.weekdays.includes(d)).map(([, l]) => l).join(" ")}</span>}
            {x.document_ids.map((id) => docById.get(id)).filter(Boolean).map((d) => <button key={d!.id} className="chip" onClick={() => setView(d!)}>📎 {d!.filename}</button>)}
          </div>
          {x.notes && <div className="small muted" style={{ marginTop: 6, whiteSpace: "pre-wrap" }}>{x.notes}</div>}
        </div>
        <div className="row" style={{ alignItems: "flex-start" }}>
          {x.status !== "vencida" && <button className="ghost" onClick={() => restock(x)} title="Cargar cuántas pastillas tenés ahora">📦 Stock</button>}
          <button className="ghost" onClick={() => renew(x)} title="Cargar la receta siguiente">↻ Renovar</button>
          <button className="ghost" onClick={() => setEdit({ ...x })} aria-label="Editar">✎</button>
          <button className="ghost danger" onClick={() => remove(x)} aria-label="Borrar">🗑</button>
        </div>
      </li>
    );
  };

  return (
    <div className="stack">
      <div className="spread">
        <p className="muted small" style={{ margin: 0, maxWidth: 620 }}>
          Cargá las recetas a mano: medicamento, droga, cómo tomarla y la vigencia. Las alarmas de toma y los avisos para pedir otra receta suenan en la app Android.
        </p>
        <button className="primary" onClick={() => setEdit(blank())}>＋ Nueva receta</button>
      </div>
      {current.length === 0 ? <div className="card empty">No hay recetas vigentes.</div> : <ul className="timeline">{current.map(card)}</ul>}
      {old.length > 0 && (
        <div>
          <button className="ghost" onClick={() => setShowOld(!showOld)}>{showOld ? "▾" : "▸"} Vencidas ({old.length})</button>
          {showOld && <ul className="timeline" style={{ marginTop: 10, opacity: 0.85 }}>{old.map(card)}</ul>}
        </div>
      )}
      {edit && <PrescriptionEditor personId={personId} draft={edit} docs={docs} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); load(); onChange(); }} />}
      {view && <DocViewer personId={personId} doc={view} onClose={() => setView(null)} />}
    </div>
  );
}

function PrescriptionEditor({ personId, draft, docs, onClose, onSaved }: { personId: string; draft: Draft; docs: Doc[]; onClose: () => void; onSaved: () => void }) {
  const { toast } = useApp();
  const [f, setF] = useState<Draft>(draft);
  const [every, setEvery] = useState("8");
  const [first, setFirst] = useState(draft.alarms[0] ?? "08:00");
  const [files, setFiles] = useState<File[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setF((x) => ({ ...x, [k]: v }));

  const setAlarm = (i: number, v: string) => set("alarms", f.alarms.map((a, j) => (j === i ? v : a)));
  const addAlarm = () => set("alarms", [...f.alarms, f.alarms.length ? f.alarms[f.alarms.length - 1] : "08:00"]);
  // "Cada N horas desde HH:MM": arma todos los horarios del día.
  const fillEvery = () => {
    const n = Number(every);
    const [h, m] = first.split(":").map(Number);
    if (!(n >= 1 && n <= 24) || Number.isNaN(h)) return;
    const out: string[] = [];
    for (let t = h * 60 + (m || 0), i = 0; i < Math.floor(24 / n); i++, t += n * 60) {
      const x = t % 1440;
      out.push(`${String(Math.floor(x / 60)).padStart(2, "0")}:${String(x % 60).padStart(2, "0")}`);
    }
    set("alarms", out);
  };
  // Sin días elegidos = todos los días (se muestran todos marcados).
  const toggleDay = (d: number) => {
    const cur = f.weekdays.length ? f.weekdays : WEEKDAYS.map(([x]) => x);
    const next = cur.includes(d) ? cur.filter((x) => x !== d) : [...cur, d];
    if (next.length) set("weekdays", next.length === 7 ? [] : next.sort());
  };
  const toggleDoc = (id: string) => set("document_ids", f.document_ids.includes(id) ? f.document_ids.filter((x) => x !== id) : [...f.document_ids, id]);

  // Stock: se muestra lo que queda hoy; si se cambia, el servidor toma la cantidad como contada hoy.
  const [count, setCount] = useState(draft.pills_left !== undefined && draft.pills_per_day > 0 ? fmtNum(draft.pills_left, 1) : f.pills_stock ? String(f.pills_stock) : "");
  const [counted, setCounted] = useState(false);
  const remindOn = f.remind_days > 0 ? addDays(f.remind_ref === "desde" ? f.valid_from : f.valid_to, -f.remind_days) : "";

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const { id, ...body } = f;
      const stockN = Number(count.replace(",", ".")) || 0;
      const perDay = Number(f.pills_per_day) || (counted && stockN > 0 ? Math.max(1, f.alarms.filter(Boolean).length) : 0);
      const payload = {
        ...toInput(body as Partial<Prescription>), alarms: f.alarms.filter(Boolean), remind_days: Number(f.remind_days) || 0,
        pills_stock: counted || !id ? stockN : f.pills_stock, stock_counted: counted, pills_per_day: perDay, stock_alert_days: Number(f.stock_alert_days) || 0,
      };
      const x = id
        ? await api.put<Prescription>(`/api/persons/${personId}/prescriptions/${id}`, payload)
        : await api.post<Prescription>(`/api/persons/${personId}/prescriptions`, payload);
      const ids = [...x.document_ids];
      for (const file of files) {
        const fd = new FormData();
        fd.append("file", file);
        fd.append("date", f.valid_from);
        fd.append("category", "receta");
        fd.append("description", `Receta de ${rxName(f)}`);
        const d = await api.post<Doc>(`/api/persons/${personId}/documents`, fd);
        ids.push(d.id);
      }
      if (files.length) await api.put(`/api/persons/${personId}/prescriptions/${x.id}`, { ...payload, document_ids: ids });
      toast("Receta guardada");
      onSaved();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Error");
    } finally {
      setBusy(false);
    }
  };

  const recetas = docs.filter((d) => d.category === "receta" || f.document_ids.includes(d.id));

  return (
    <Modal title={f.id ? "Editar receta" : "Nueva receta"} onClose={onClose}>
      <form onSubmit={save} className="stack">
        <div className="form">
          <label>Medicamento (nombre comercial)<input value={f.medication} onChange={(e) => set("medication", e.target.value)} placeholder="Ej.: Losacor" autoFocus /></label>
          <label>Droga / principio activo<input value={f.drug} onChange={(e) => set("drug", e.target.value)} placeholder="Ej.: Losartán" /></label>
          <label>Presentación<input value={f.presentation} onChange={(e) => set("presentation", e.target.value)} placeholder="Ej.: comprimidos 50 mg x 30" /></label>
          <label>Dosis<input value={f.dose} onChange={(e) => set("dose", e.target.value)} placeholder="Ej.: 1 comprimido" /></label>
          <label className="full">Cómo tomarla<textarea rows={2} value={f.instructions} onChange={(e) => set("instructions", e.target.value)} placeholder="Ej.: cada 12 horas, con comida, durante 30 días" /></label>
          <label>Cantidad recetada<input value={f.quantity} onChange={(e) => set("quantity", e.target.value)} placeholder="Ej.: 2 cajas" /></label>
          <label>Médico/a<input value={f.professional} onChange={(e) => set("professional", e.target.value)} /></label>
          <label>Vigencia desde *<DateInput value={f.valid_from} onChange={(v) => set("valid_from", v)} required /></label>
          <label>Vigencia hasta *<DateInput value={f.valid_to} min={f.valid_from} onChange={(v) => set("valid_to", v)} required /></label>
          <label className="check full"><input type="checkbox" checked={f.chronic} onChange={(e) => set("chronic", e.target.checked)} /> Tratamiento prolongado (hay que renovar la receta)</label>
        </div>

        <fieldset className="box">
          <legend>⏰ Alarmas de toma</legend>
          <div className="row">
            {f.alarms.map((a, i) => (
              <span key={i} className="row" style={{ gap: 2 }}>
                <input type="time" value={a} onChange={(e) => setAlarm(i, e.target.value)} style={{ width: 120 }} aria-label={`Alarma ${i + 1}`} />
                <button type="button" className="ghost" onClick={() => set("alarms", f.alarms.filter((_, j) => j !== i))} aria-label="Quitar alarma">✕</button>
              </span>
            ))}
            {f.alarms.length < 12 && <button type="button" onClick={addAlarm}>＋ Horario</button>}
          </div>
          <div className="row small">
            Cada <input inputMode="numeric" value={every} onChange={(e) => setEvery(e.target.value)} style={{ width: 56 }} aria-label="Cada cuántas horas" /> horas desde
            <input type="time" value={first} onChange={(e) => setFirst(e.target.value)} style={{ width: 120 }} aria-label="Primera toma" />
            <button type="button" onClick={fillEvery}>Armar horarios</button>
          </div>
          {f.alarms.length > 0 && (
            <div className="row small">
              Días:
              {WEEKDAYS.map(([d, l]) => (
                <button type="button" key={d} className={"chip" + (f.weekdays.length === 0 || f.weekdays.includes(d) ? " on" : "")} onClick={() => toggleDay(d)}>{l}</button>
              ))}
              <span className="muted">{f.weekdays.length === 0 ? "todos los días" : ""}</span>
            </div>
          )}
          <div className="muted small">Suenan mientras la receta está vigente, en los teléfonos con la app.</div>
        </fieldset>

        <fieldset className="box">
          <legend>🔔 Aviso para pedir otra receta</legend>
          <div className="row small">
            Avisarme
            <input type="number" min={0} max={120} value={f.remind_days} onChange={(e) => set("remind_days", Number(e.target.value))} style={{ width: 72 }} aria-label="Días antes" />
            días antes de
            <select value={f.remind_ref} onChange={(e) => set("remind_ref", e.target.value as Draft["remind_ref"])} style={{ width: "auto" }} aria-label="Fecha de referencia">
              <option value="hasta">que venza (vigencia hasta)</option>
              <option value="desde">que empiece (vigencia desde)</option>
            </select>
          </div>
          <div className="muted small">{remindOn ? `El aviso llega el ${fmtDate(remindOn)}.` : "Con 0 días no hay aviso."}</div>
        </fieldset>

        <fieldset className="box">
          <legend>💊 Stock de pastillas</legend>
          <div className="row small">
            Tengo
            <input inputMode="decimal" value={count} onChange={(e) => { setCount(e.target.value); setCounted(true); }} style={{ width: 80 }} aria-label="Pastillas que quedan" placeholder="30" />
            pastillas y tomo
            <input inputMode="decimal" value={f.pills_per_day || ""} onChange={(e) => set("pills_per_day", Number(e.target.value.replace(",", ".")) || 0)} style={{ width: 64 }} aria-label="Pastillas por día" placeholder={String(Math.max(1, f.alarms.filter(Boolean).length))} />
            por día
          </div>
          <div className="row small">
            Avisarme
            <input type="number" min={0} max={120} value={f.stock_alert_days} onChange={(e) => set("stock_alert_days", Number(e.target.value))} style={{ width: 72 }} aria-label="Días antes de quedarme sin pastillas" />
            días antes de quedarme sin pastillas
          </div>
          <div className="muted small">Es un aviso aparte del de pedir receta. Con los días de toma elegidos arriba se descuentan solo esos días. Cuando compres, actualizá la cantidad.</div>
        </fieldset>

        <label>Notas<textarea rows={2} value={f.notes} onChange={(e) => set("notes", e.target.value)} /></label>
        {recetas.length > 0 && (
          <div>
            <div className="small muted" style={{ marginBottom: 6 }}>Adjuntar la receta escaneada</div>
            <div className="chips">
              {recetas.slice(0, 30).map((d) => (
                <button type="button" key={d.id} className={"chip" + (f.document_ids.includes(d.id) ? " on" : "")} onClick={() => toggleDoc(d.id)}>
                  {d.filename} <span>· {CATEGORY_LABELS[d.category]} {fmtDate(d.date)}</span>
                </button>
              ))}
            </div>
          </div>
        )}
        <label>Subir foto o PDF de la receta
          <input type="file" multiple accept="application/pdf,image/jpeg,image/png,image/webp" onChange={(e) => setFiles(Array.from(e.target.files ?? []))} />
        </label>
        {error && <div className="error" role="alert">{error}</div>}
        <div className="row"><button className="primary" disabled={busy}>{busy ? "Guardando…" : "Guardar"}</button><button type="button" onClick={onClose}>Cancelar</button></div>
      </form>
    </Modal>
  );
}
