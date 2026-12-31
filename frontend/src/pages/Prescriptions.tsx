import { useCallback, useEffect, useState } from "react";
import { api, ApiError, CATEGORY_LABELS, fmtDate, fmtNum, fmtPills, today } from "../api";
import { useApp } from "../App";
import { Modal } from "../components/Modal";
import type { Doc, Pickup, Prescription, ScheduleSlot } from "../types";
import { DocViewer } from "./Documents";
import { DateInput } from "../components/DateInput";

type Computed = "id" | "person_id" | "created_at" | "status" | "remind_on" | "remind_due" | "stock_date" | "pills_left" | "runs_out_on" | "stock_alert_on" | "stock_due" | "pickups" | "picked_up" | "last_pickup" | "doses_today" | "treatment_days" | "has_next_rx" | "needs_renewal";
type Draft = Omit<Prescription, Computed> & { id?: string; pills_left?: number };
export type Kind = Prescription["kind"];

export const WEEKDAYS: [number, string][] = [[1, "Lu"], [2, "Ma"], [3, "Mi"], [4, "Ju"], [5, "Vi"], [6, "Sá"], [7, "Do"]];

const addDays = (iso: string, n: number) => {
  const d = new Date(iso + "T12:00:00");
  d.setDate(d.getDate() + n);
  return d.toISOString().slice(0, 10);
};

export const daysUntil = (iso: string) => Math.round((new Date(iso + "T12:00:00").getTime() - new Date(today() + "T12:00:00").getTime()) / 86400000);

export const isOTC = (x: Pick<Prescription, "kind">) => x.kind === "venta_libre";
/** Se está tomando: ni vencida ni suspendida. */
export const isActive = (x: Pick<Prescription, "status">) => x.status !== "vencida" && x.status !== "suspendida";

// En Argentina una receta común vale 30 días desde la fecha de emisión. Los de venta libre no vencen.
const blank = (kind: Kind = "receta"): Draft => ({
  kind, suspended: false,
  medication: "", drug: "", presentation: "", dose: "", instructions: "", quantity: "", professional: "",
  valid_from: kind === "receta" ? today() : "", valid_to: kind === "receta" ? addDays(today(), 29) : "", treatment_from: "", treatment_to: "", chronic: false, schedule: [], alarms: [], weekdays: [],
  remind_days: kind === "receta" ? 7 : 0, remind_ref: "hasta", notes: "", document_ids: [],
  pills_stock: 0, pills_per_day: 0, stock_alert_days: 5,
});

// Lo que acepta la API al crear o modificar (rechaza campos desconocidos como status o person_id).
const INPUT_KEYS = ["kind", "suspended", "medication", "drug", "presentation", "dose", "instructions", "quantity", "professional", "valid_from", "valid_to", "treatment_from", "treatment_to", "chronic", "schedule", "alarms", "weekdays", "remind_days", "remind_ref", "notes", "document_ids", "pills_stock", "pills_per_day", "stock_alert_days"] as const;
export const toInput = (x: Partial<Prescription>) => Object.fromEntries(INPUT_KEYS.filter((k) => x[k] !== undefined).map((k) => [k, x[k]]));

/** Cantidades para elegir en cada toma. */
const QTYS = [0.25, 0.5, 0.75, 1, 1.5, 2, 2.5, 3, 4];
const sumPills = (s: ScheduleSlot[]) => Math.round(s.reduce((a, x) => a + x.pills, 0) * 100) / 100;
/** Cambia las pastillas por día: si tiene horarios con cantidades distintas, se reparten en partes iguales. */
export const withPerDay = (x: Pick<Prescription, "schedule">, pd: number) => ({
  pills_per_day: pd,
  schedule: x.schedule.length && Math.abs(sumPills(x.schedule) - pd) > 1e-6 ? x.schedule.map((s) => ({ ...s, pills: pd / x.schedule.length })) : x.schedule,
});

const pills = (n: number) => `${fmtNum(n, 1)} pastilla${n === 1 ? "" : "s"}`;
/** "comp. 50 mg x 30" → 30: el tamaño de la caja, para sugerir cuántas se compraron. */
export const boxSize = (x: Pick<Prescription, "presentation">) => Number(/x\s*(\d+)/i.exec(x.presentation)?.[1] ?? 0);
export const tracked = (x: Prescription) => x.pills_per_day > 0 && !!x.stock_date;
const money = (n: number) => `$ ${fmtNum(n, 2)}`;

/** Texto del stock de pastillas: cuántas quedan y cuándo se terminan (aparte del aviso de receta). */
export function stockText(x: Prescription) {
  if (!x.runs_out_on || !isActive(x)) return "";
  const n = daysUntil(x.runs_out_on);
  const buy = isOTC(x) ? "Comprá más." : "Retirá más en la farmacia (o pedí la receta).";
  if (n <= 0) return `Se terminaron las pastillas (${fmtDate(x.runs_out_on)}). ${buy}`;
  const when = `se terminan el ${fmtDate(x.runs_out_on)} (en ${n} día${n === 1 ? "" : "s"})`;
  return x.stock_due ? `Quedan ${pills(x.pills_left)}: ${when}. ${buy}` : `Quedan ${pills(x.pills_left)}, ${when}`;
}

export const rxName = (x: Pick<Prescription, "medication" | "drug">) => x.medication || x.drug;

export function treatmentText(x: Pick<Prescription, "treatment_from" | "treatment_to" | "treatment_days">) {
  if (!x.treatment_from && !x.treatment_to) return "";
  if (x.treatment_from && x.treatment_to) {
    const days = x.treatment_days ?? (daysUntil(x.treatment_to) - daysUntil(x.treatment_from) + 1);
    return `Tratamiento: ${fmtDate(x.treatment_from)} al ${fmtDate(x.treatment_to)} (${days} día${days === 1 ? "" : "s"})`;
  }
  if (x.treatment_from) return `Tratamiento desde el ${fmtDate(x.treatment_from)}`;
  return `Tratamiento hasta el ${fmtDate(x.treatment_to!)}`;
}

/** Texto corto del aviso para pedir otra receta. */
export function remindText(x: Prescription) {
  if (!x.remind_on || !isActive(x)) return "";
  const n = daysUntil(x.remind_on);
  if (x.remind_due) return x.remind_ref === "desde" ? `Pedí la receta: empieza a valer el ${fmtDate(x.valid_from)}` : `Pedí otra receta: vence el ${fmtDate(x.valid_to)}`;
  return `Aviso para pedir otra receta el ${fmtDate(x.remind_on)}${n <= 30 ? ` (en ${n} día${n === 1 ? "" : "s"})` : ""}`;
}

/** Texto del retiro: si la receta ya se retiró de la farmacia (o cuándo se compró el de venta libre). */
export function pickupText(x: Prescription) {
  const last = x.pickups[0];
  if (isOTC(x)) return last ? `Última compra el ${fmtDate(last.date)}${last.pharmacy ? ` en ${last.pharmacy}` : ""}` : "";
  if (last) return `Retirada el ${fmtDate(last.date)}${last.pharmacy ? ` en ${last.pharmacy}` : ""}${x.pickups.length > 1 ? ` (${x.pickups.length} retiros)` : ""}`;
  return isActive(x) ? "Todavía no la retiraste de la farmacia" : "";
}

const STATUS: Record<Prescription["status"], [string, string]> = {
  vigente: ["Vigente", "var(--ok)"], futura: ["Todavía no vigente", "var(--warn)"], vencida: ["Vencida", "var(--text-secondary)"], suspendida: ["Suspendida", "var(--text-secondary)"],
};

type PickupRow = Pickup & { rx: Prescription };

export function Prescriptions({ personId, onChange, startNew }: { personId: string; onChange: () => void; startNew?: Kind }) {
  const { toast } = useApp();
  const [list, setList] = useState<Prescription[] | null>(null);
  const [docs, setDocs] = useState<Doc[]>([]);
  const [edit, setEdit] = useState<Draft | null>(startNew ? blank(startNew) : null);
  const [showOld, setShowOld] = useState(false);
  const [showSuspended, setShowSuspended] = useState(false);
  const [showHistory, setShowHistory] = useState(false);
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});
  const [open, setOpen] = useState<Set<string>>(new Set());
  const toggleSection = (key: string) => setCollapsed((c) => ({ ...c, [key]: !c[key] }));
  const [pickup, setPickup] = useState<Prescription | null>(null);
  const [view, setView] = useState<Doc | null>(null);

  const load = useCallback(async () => {
    const [x, d] = await Promise.all([api.get<Prescription[]>(`/api/persons/${personId}/prescriptions`), api.get<Doc[]>(`/api/persons/${personId}/documents`)]);
    setList(x);
    setDocs(d);
  }, [personId]);
  useEffect(() => { load(); }, [load]);
  const changed = () => { load(); onChange(); };

  const remove = async (x: Prescription) => {
    if (!confirm(`¿Borrar ${isOTC(x) ? "" : "la receta de "}${rxName(x)}? También se borra su historial de retiros.`)) return;
    await api.del(`/api/persons/${personId}/prescriptions/${x.id}`);
    toast(isOTC(x) ? "Medicamento borrado" : "Receta borrada");
    changed();
  };

  // Renovar: copia la receta con la vigencia siguiente (mismo largo, empezando el día después).
  const renew = (x: Prescription) => {
    const len = daysUntil(x.valid_to) - daysUntil(x.valid_from);
    const from = x.valid_to < today() ? today() : addDays(x.valid_to, 1);
    setEdit({ ...(toInput(x) as Draft), pills_left: x.pills_left, valid_from: from, valid_to: addDays(from, len), document_ids: [], suspended: false });
  };

  // Compró otra caja: se carga cuántas hay ahora y desde hoy se descuentan las tomas.
  const restock = async (x: Prescription) => {
    const v = prompt(`¿Cuántas pastillas de ${rxName(x)} tenés ahora?`, x.pills_per_day > 0 ? fmtNum(x.pills_left, 1) : "");
    if (v === null) return;
    const n = Number(v.replace(",", "."));
    if (!Number.isFinite(n) || n < 0) return toast("Cantidad inválida");
    await api.put(`/api/persons/${personId}/prescriptions/${x.id}`, { ...toInput(x), pills_stock: n, stock_counted: true, ...withPerDay(x, x.pills_per_day || Math.max(1, x.schedule.length)),stock_alert_days: x.stock_alert_days || 5 });
    toast("Stock actualizado");
    changed();
  };

  // Suspender: deja de tomarla (sin alarmas ni avisos), sin borrar el historial.
  const suspend = async (x: Prescription) => {
    await api.put(`/api/persons/${personId}/prescriptions/${x.id}`, { ...toInput(x), suspended: !x.suspended });
    toast(x.suspended ? "Reanudada: vuelven las alarmas y los avisos" : "Suspendida: sin alarmas ni avisos");
    changed();
  };

  const removePickup = async (x: Prescription, k: Pickup) => {
    if (!confirm(`¿Borrar el ${isOTC(x) ? "registro de compra" : "retiro"} del ${fmtDate(k.date)}? El stock no cambia: si hace falta, corregilo aparte.`)) return;
    await api.del(`/api/persons/${personId}/prescriptions/${x.id}/pickups/${k.id}`);
    toast("Borrado del historial");
    changed();
  };

  const toggleOpen = (id: string) => setOpen((s) => { const n = new Set(s); if (n.has(id)) n.delete(id); else n.add(id); return n; });

  if (!list) return <div className="center"><div className="spinner" /></div>;
  const current = list.filter(isActive).sort((a, b) => Number(b.stock_due || b.remind_due) - Number(a.stock_due || a.remind_due) || (a.valid_to || "9").localeCompare(b.valid_to || "9"));
  const suspended = list.filter((x) => x.status === "suspendida");
  const old = list.filter((x) => x.status === "vencida");
  const docById = new Map(docs.map((d) => [d.id, d]));
  const history: PickupRow[] = list.flatMap((rx) => rx.pickups.map((k) => ({ ...k, rx }))).sort((a, b) => b.date.localeCompare(a.date) || b.created_at.localeCompare(a.created_at));
  const pharmacies = [...new Set(history.map((k) => k.pharmacy).filter(Boolean))];
  const yearAgo = addDays(today(), -365);
  const spent = history.filter((k) => k.date >= yearAgo).reduce((a, k) => a + (k.price || 0), 0);

  const card = (x: Prescription) => {
    const otc = isOTC(x);
    const [label, color] = otc && x.status !== "suspendida" ? ["Venta libre", "var(--brand)"] : STATUS[x.status];
    const rt = remindText(x);
    const st = stockText(x);
    const pt = pickupText(x);
    return (
      <li key={x.id} className="rx" style={x.remind_due || x.stock_due ? { borderColor: "var(--warn)" } : {}}>
        <div>
          <div className="spread" style={{ alignItems: "baseline" }}>
            <h3>{otc ? "🛒 " : ""}{rxName(x)}{x.medication && x.drug && <span className="muted" style={{ fontWeight: 400 }}> · {x.drug}</span>}</h3>
            <span className="chip" style={{ color, borderColor: color }}>{label}{x.chronic && " · crónica"}</span>
          </div>
          <div className="small muted">{[x.presentation, x.dose, x.quantity && `Cantidad: ${x.quantity}`, x.professional].filter(Boolean).join(" · ")}</div>
          {x.instructions && <div className="small" style={{ marginTop: 6, whiteSpace: "pre-wrap" }}><b>Cómo tomarla:</b> {x.instructions}</div>}
          {!otc && <div className="small" style={{ marginTop: 6 }}><b>Vigencia de la receta:</b> {fmtDate(x.valid_from)} al {fmtDate(x.valid_to)}</div>}
          {treatmentText(x) && <div className="small" style={{ marginTop: 4 }}>📅 <b>{treatmentText(x)}</b></div>}
          {pt && <div className="small" style={{ marginTop: 4, color: x.picked_up ? "var(--ok)" : "var(--text-secondary)" }}>{x.picked_up ? (otc ? "🛒" : "✔") : "⏳"} {pt}</div>}
          {!otc && x.chronic && x.picked_up && x.needs_renewal && (
            <div className="notice alert-chronic small" style={{ marginTop: 8 }} role="alert">
              <b>⚠ Tratamiento crónico sin próxima receta:</b> esta vence el {fmtDate(x.valid_to)}. Recordá pedir una nueva receta al médico.{" "}
              <button type="button" className="link-btn" onClick={() => renew(x)}>↻ Cargar próxima</button>
            </div>
          )}
          {rt && <div className="small" style={{ marginTop: 4, color: x.remind_due ? "var(--warn)" : undefined, fontWeight: x.remind_due ? 600 : 400 }}>🔔 {rt}</div>}
          {st && <div className="small" style={{ marginTop: 4, color: x.stock_due ? "var(--danger)" : undefined, fontWeight: x.stock_due ? 600 : 400 }}>💊 {st}</div>}
          <div className="chips" style={{ marginTop: 8 }}>
            {x.schedule.map((s) => <span className="chip" key={s.time} title={s.alarm ? "Con alarma" : "Sin alarma"}>{s.alarm ? "⏰" : "🔕"} {s.time}{s.pills > 0 && ` · ${fmtPills(s.pills)}`}</span>)}
            {x.schedule.length > 0 && x.weekdays.length > 0 && <span className="chip">{WEEKDAYS.filter(([d]) => x.weekdays.includes(d)).map(([, l]) => l).join(" ")}</span>}
            {x.document_ids.map((id) => docById.get(id)).filter(Boolean).map((d) => <button key={d!.id} className="chip" onClick={() => setView(d!)}>📎 {d!.filename}</button>)}
            {x.pickups.length > 0 && <button className="chip" onClick={() => toggleOpen(x.id)}>🧾 Historial ({x.pickups.length}) {open.has(x.id) ? "▾" : "▸"}</button>}
          </div>
          {open.has(x.id) && (
            <ul className="pickups small">
              {x.pickups.map((k) => (
                <li key={k.id}>
                  <span><b>{fmtDate(k.date)}</b> {[k.pharmacy, k.quantity, k.pills > 0 && `+${pills(k.pills)}`, k.price > 0 && money(k.price), k.notes].filter(Boolean).join(" · ")}<span className="muted"> · {k.by}</span></span>
                  <button className="ghost" onClick={() => removePickup(x, k)} aria-label="Borrar del historial">✕</button>
                </li>
              ))}
            </ul>
          )}
          {x.notes && <div className="small muted" style={{ marginTop: 6, whiteSpace: "pre-wrap" }}>{x.notes}</div>}
        </div>
        <div className="row" style={{ alignItems: "flex-start", flexWrap: "wrap", justifyContent: "flex-end" }}>
          {x.status !== "vencida" && <button className={x.picked_up || otc ? "" : "primary"} onClick={() => setPickup(x)} title={otc ? "Registrar una compra" : "Marcar que retiraste la receta de la farmacia"}>{otc ? "🛒 Compré" : "✔ Retirada"}</button>}
          {isActive(x) && <button className="ghost" onClick={() => restock(x)} title="Cargar cuántas pastillas tenés ahora">📦 Stock</button>}
          {!otc && <button className="ghost" onClick={() => renew(x)} title="Cargar la receta siguiente">↻ Renovar</button>}
          {x.status !== "vencida" && <button className="ghost" onClick={() => suspend(x)} title={x.suspended ? "Volver a tomarla" : "Dejé de tomarla: sin alarmas ni avisos"}>{x.suspended ? "▶ Reanudar" : "⏸ Suspender"}</button>}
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
          Cargá tus medicamentos con receta (vigencia, duración del tratamiento y cómo tomarlos) y los de venta libre. Marcá cuándo retirás o comprás: queda el historial y se suman al stock. Las alarmas y avisos suenan en la app Android.
        </p>
        <div className="row">
          <button onClick={() => setEdit(blank("venta_libre"))}>＋ Venta libre</button>
          <button className="primary" onClick={() => setEdit(blank())}>＋ Nuevo medicamento</button>
        </div>
      </div>
      {current.length === 0 && <div className="card empty">No hay medicamentos activos ni recetas vigentes.</div>}
      {([
        ["pendientes", "⏳ Pendientes de retirar", current.filter((x) => !isOTC(x) && !x.picked_up)],
        ["retiradas", "✔ Retiradas", current.filter((x) => !isOTC(x) && x.picked_up)],
        ["venta_libre", "🛒 Venta libre", current.filter(isOTC)],
      ] as [string, string, Prescription[]][]).filter(([, , xs]) => xs.length > 0).map(([key, title, xs]) => {
        const isClosed = !!collapsed[key];
        return (
          <div key={key}>
            <button type="button" className="section-toggle" onClick={() => toggleSection(key)} aria-expanded={!isClosed}>
              <span className="chev">{isClosed ? "▸" : "▾"}</span>
              <span className="section-title">{title}</span>
              <span className="chip count">{xs.length}</span>
            </button>
            {!isClosed && <ul className="timeline" style={{ marginTop: 10 }}>{xs.map(card)}</ul>}
          </div>
        );
      })}
      {suspended.length > 0 && (
        <div>
          <button className="ghost" onClick={() => setShowSuspended(!showSuspended)}>{showSuspended ? "▾" : "▸"} Suspendidas ({suspended.length})</button>
          {showSuspended && <ul className="timeline" style={{ marginTop: 10, opacity: 0.85 }}>{suspended.map(card)}</ul>}
        </div>
      )}
      {old.length > 0 && (
        <div>
          <button className="ghost" onClick={() => setShowOld(!showOld)}>{showOld ? "▾" : "▸"} Vencidas ({old.length})</button>
          {showOld && <ul className="timeline" style={{ marginTop: 10, opacity: 0.85 }}>{old.map(card)}</ul>}
        </div>
      )}
      {history.length > 0 && (
        <div className="card">
          <div className="spread">
            <h2 style={{ margin: 0 }}>🧾 Historial de retiros y compras</h2>
            <button className="ghost" onClick={() => setShowHistory(!showHistory)}>{showHistory ? "Ocultar" : `Ver (${history.length})`}</button>
          </div>
          {spent > 0 && <div className="muted small" style={{ marginTop: 4 }}>Gastado en los últimos 12 meses: <b>{money(spent)}</b></div>}
          {showHistory && (
            <div className="table-wrap" style={{ marginTop: 10 }}>
              <table>
                <thead><tr><th>Fecha</th><th>Medicamento</th><th>Farmacia</th><th>Cantidad</th><th>Pastillas</th><th>Precio</th><th>Cargó</th></tr></thead>
                <tbody>
                  {history.map((k) => (
                    <tr key={k.id}>
                      <td>{fmtDate(k.date)}</td>
                      <td>{rxName(k.rx)} <span className="muted small">{isOTC(k.rx) ? "venta libre" : "receta"}</span></td>
                      <td>{k.pharmacy || "—"}</td>
                      <td>{k.quantity || "—"}</td>
                      <td>{k.pills > 0 ? `+${fmtNum(k.pills, 1)}` : "—"}</td>
                      <td>{k.price > 0 ? money(k.price) : "—"}</td>
                      <td className="muted">{k.by}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
      {edit && <PrescriptionEditor personId={personId} draft={edit} docs={docs} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); changed(); }} />}
      {pickup && <PickupDialog personId={personId} x={pickup} pharmacies={pharmacies} onClose={() => setPickup(null)} onDone={() => { setPickup(null); changed(); }} />}
      {view && <DocViewer personId={personId} doc={view} onClose={() => setView(null)} />}
    </div>
  );
}

/** Retiro de la farmacia (receta) o compra (venta libre): queda en el historial y suma al stock. */
export function PickupDialog({ personId, x, pharmacies = [], onClose, onDone }: { personId: string; x: Prescription; pharmacies?: string[]; onClose: () => void; onDone: () => void }) {
  const { toast } = useApp();
  const otc = isOTC(x);
  const has = tracked(x);
  const [date, setDate] = useState(today());
  const [pharmacy, setPharmacy] = useState(x.pickups[0]?.pharmacy ?? "");
  const [quantity, setQuantity] = useState(otc ? "1 caja" : x.quantity);
  const [pillsN, setPillsN] = useState(boxSize(x) ? String(boxSize(x)) : "");
  const [price, setPrice] = useState("");
  const [notes, setNotes] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const n = Number(pillsN.trim().replace(",", ".")) || 0;
  const pr = Number(price.trim().replace(/\./g, "").replace(",", ".")) || 0;

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    if (n < 0) return setError("Cantidad de pastillas inválida");
    setBusy(true);
    try {
      await api.post(`/api/persons/${personId}/prescriptions/${x.id}/pickups`, { date, pharmacy, quantity, pills: n, price: pr, notes });
      if (!otc && x.chronic && !x.has_next_rx) {
        toast(`⚠ Retirada. Atención: tratamiento crónico sin próxima receta (vence el ${fmtDate(x.valid_to)}).`);
      } else {
        toast(otc ? "Compra registrada" : "Receta marcada como retirada");
      }
      onDone();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "No se pudo guardar");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal title={`${otc ? "Compré" : "Retiré"} ${rxName(x)}`} onClose={onClose}>
      <form onSubmit={save} className="stack">
        <div className="form">
          <label>{otc ? "Fecha de compra" : "Fecha de retiro"}<DateInput value={date} max={today()} onChange={setDate} required /></label>
          <label>Farmacia<input value={pharmacy} onChange={(e) => setPharmacy(e.target.value)} list="pharmacies" placeholder="Ej.: Farmacia del centro" /></label>
          <label>Cantidad<input value={quantity} onChange={(e) => setQuantity(e.target.value)} placeholder="Ej.: 2 cajas" /></label>
          <label>Pastillas a sumar al stock<input inputMode="decimal" value={pillsN} onChange={(e) => setPillsN(e.target.value)} placeholder="0 = no tocar el stock" autoFocus /></label>
          <label>Precio (opcional)<input inputMode="decimal" value={price} onChange={(e) => setPrice(e.target.value)} placeholder="$" /></label>
          <label>Notas<input value={notes} onChange={(e) => setNotes(e.target.value)} placeholder={otc ? "" : "Ej.: faltó una caja, volver el lunes"} /></label>
        </div>
        <datalist id="pharmacies">{pharmacies.map((p) => <option key={p} value={p} />)}</datalist>
        {!otc && x.chronic && !x.has_next_rx && (
          <div className="notice alert-chronic small" role="alert">
            <b>⚠ Atención — tratamiento crónico sin próxima receta:</b> esta receta vence el {fmtDate(x.valid_to)} y no tenés cargada una posterior. Al retirar, recordá pedir una nueva al médico.
          </div>
        )}
        {n > 0 && (
          <div className="notice small">
            {has ? <>Tenés {fmtNum(x.pills_left, 1)} + {fmtNum(n, 1)} = <b>{fmtNum(x.pills_left + n, 1)}</b> pastillas{x.pills_per_day > 0 && <> (unos {Math.floor((x.pills_left + n) / x.pills_per_day)} días de toma)</>}.</>
              : <>Se cargan <b>{fmtNum(x.pills_stock + n, 1)}</b> pastillas. Para saber cuándo se terminan, indicá cuántas tomás por día en <i>📦 Stock</i> o en Pastillas.</>}
          </div>
        )}
        {error && <div className="error" role="alert">{error}</div>}
        <div className="row"><button className="primary" disabled={busy}>{busy ? "Guardando…" : "Guardar"}</button><button type="button" onClick={onClose}>Cancelar</button></div>
      </form>
    </Modal>
  );
}

function PrescriptionEditor({ personId, draft, docs, onClose, onSaved }: { personId: string; draft: Draft; docs: Doc[]; onClose: () => void; onSaved: () => void }) {
  const { toast } = useApp();
  const [f, setF] = useState<Draft>(draft);
  const [every, setEvery] = useState("8");
  const [first, setFirst] = useState(draft.schedule[0]?.time ?? "08:00");
  const [files, setFiles] = useState<File[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setF((x) => ({ ...x, [k]: v }));
  const pickupCount = (draft as Partial<Prescription>).pickups?.length ?? 0;

  // Reiniciar retiros: borra el historial y vuelve a quedar pendiente de retirar (el stock no cambia).
  const resetPickups = async () => {
    if (!confirm(`¿Reiniciar los ${pickupCount} ${isOTC(f) ? "registros de compra" : "retiros"} de ${rxName(f as Prescription)}? Se borra el historial y ${isOTC(f) ? "queda sin compras" : "vuelve a quedar pendiente de retirar"}. El stock no cambia.`)) return;
    setBusy(true);
    try {
      await api.del(`/api/persons/${personId}/prescriptions/${f.id}/pickups`);
      toast(isOTC(f) ? "Compras reiniciadas" : "Retiros reiniciados: pendiente de retirar");
      onSaved();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo reiniciar");
    } finally {
      setBusy(false);
    }
  };

  const setSlot = (i: number, v: Partial<ScheduleSlot>) => set("schedule", f.schedule.map((s, j) => (j === i ? { ...s, ...v } : s)));
  const addSlot = () => {
    const last = f.schedule[f.schedule.length - 1];
    set("schedule", [...f.schedule, { time: last ? last.time : "08:00", pills: last?.pills ?? 1, alarm: true }]);
  };
  const splitHalfHalf = () => {
    set("schedule", [
      { time: "08:00", pills: 0.5, alarm: true },
      { time: "20:00", pills: 0.5, alarm: true },
    ]);
  };
  const setTreatmentDays = (n: number) => {
    const start = f.treatment_from || today();
    setF((x) => ({ ...x, treatment_from: start, treatment_to: addDays(start, n - 1) }));
  };
  const treatmentLen = f.treatment_from && f.treatment_to && f.treatment_to >= f.treatment_from
    ? daysUntil(f.treatment_to) - daysUntil(f.treatment_from) + 1
    : 0;
  const perDaySched = sumPills(f.schedule);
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
    const pills = f.schedule[0]?.pills ?? 1;
    set("schedule", out.map((time) => ({ time, pills, alarm: true })));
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
  const otc = f.kind === "venta_libre";
  const remindOn = !otc && f.remind_days > 0 ? addDays(f.remind_ref === "desde" ? f.valid_from : f.valid_to, -f.remind_days) : "";
  // Cambiar el tipo: la venta libre no tiene vigencia ni aviso de receta.
  const setKind = (k: Kind) => setF((x) => k === "venta_libre"
    ? { ...x, kind: k, valid_from: "", valid_to: "", remind_days: 0, chronic: false }
    : { ...x, kind: k, valid_from: x.valid_from || today(), valid_to: x.valid_to || addDays(today(), 29), remind_days: x.remind_days || 7 });

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const { id, ...body } = f;
      const stockN = Number(count.replace(",", ".")) || 0;
      const schedule = f.schedule.filter((s) => s.time).sort((a, b) => a.time.localeCompare(b.time));
      if (new Set(schedule.map((s) => s.time)).size < schedule.length) throw new ApiError(400, "Hay un horario repetido");
      const perDay = schedule.length ? sumPills(schedule) : Number(f.pills_per_day) || (counted && stockN > 0 ? 1 : 0);
      // Sin contar las pastillas (y sin conteo anterior) no se lleva el stock.
      const noStock = count.trim() === "" && !(draft as Partial<Prescription>).stock_date;
      const payload = {
        ...toInput(body as Partial<Prescription>), schedule, alarms: schedule.filter((s) => s.alarm).map((s) => s.time), remind_days: Number(f.remind_days) || 0,
        pills_stock: noStock ? undefined : counted || !id ? stockN : f.pills_stock, stock_counted: counted, pills_per_day: perDay, stock_alert_days: Number(f.stock_alert_days) || 0,
      };
      const x = id
        ? await api.put<Prescription>(`/api/persons/${personId}/prescriptions/${id}`, payload)
        : await api.post<Prescription>(`/api/persons/${personId}/prescriptions`, payload);
      const ids = [...x.document_ids];
      for (const file of files) {
        const fd = new FormData();
        fd.append("file", file);
        fd.append("date", f.valid_from || today());
        fd.append("category", "receta");
        fd.append("description", `${otc ? "Envase o ticket" : "Receta"} de ${rxName(f)}`);
        const d = await api.post<Doc>(`/api/persons/${personId}/documents`, fd);
        ids.push(d.id);
      }
      if (files.length) await api.put(`/api/persons/${personId}/prescriptions/${x.id}`, { ...payload, document_ids: ids });
      toast(otc ? "Medicamento guardado" : "Receta guardada");
      onSaved();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Error");
    } finally {
      setBusy(false);
    }
  };

  const recetas = docs.filter((d) => d.category === "receta" || f.document_ids.includes(d.id));

  return (
    <Modal title={otc ? (f.id ? "Editar medicamento de venta libre" : "Nuevo medicamento de venta libre") : f.id ? "Editar medicamento / receta" : "Nuevo medicamento"} onClose={onClose}>
      <form onSubmit={save} className="stack">
        <div className="row small" role="radiogroup" aria-label="Tipo">
          <button type="button" className={"chip" + (!otc ? " on" : "")} onClick={() => setKind("receta")} aria-pressed={!otc}>📝 Con receta</button>
          <button type="button" className={"chip" + (otc ? " on" : "")} onClick={() => setKind("venta_libre")} aria-pressed={otc}>🛒 Venta libre</button>
          {otc && <span className="muted">Sin vigencia: se controla el stock y te avisa cuándo comprar.</span>}
        </div>
        <div className="form">
          <label>Medicamento (nombre comercial)<input value={f.medication} onChange={(e) => set("medication", e.target.value)} placeholder={otc ? "Ej.: Aspirinetas" : "Ej.: Losacor"} autoFocus /></label>
          <label>Droga / principio activo<input value={f.drug} onChange={(e) => set("drug", e.target.value)} placeholder={otc ? "Ej.: Ácido acetilsalicílico" : "Ej.: Losartán"} /></label>
          <label>Presentación<input value={f.presentation} onChange={(e) => set("presentation", e.target.value)} placeholder={otc ? "Ej.: comprimidos 100 mg x 28" : "Ej.: comprimidos 50 mg x 30"} /></label>
          <label>Dosis<input value={f.dose} onChange={(e) => set("dose", e.target.value)} placeholder="Ej.: 1 comprimido" /></label>
          <label className="full">Cómo tomarla<textarea rows={2} value={f.instructions} onChange={(e) => set("instructions", e.target.value)} placeholder={otc ? "Ej.: una por día con el almuerzo" : "Ej.: cada 12 horas, con comida, durante 30 días"} /></label>
          {!otc && <>
            <label>Cantidad recetada<input value={f.quantity} onChange={(e) => set("quantity", e.target.value)} placeholder="Ej.: 2 cajas" /></label>
            <label>Médico/a<input value={f.professional} onChange={(e) => set("professional", e.target.value)} /></label>
            <label>Vigencia desde *<DateInput value={f.valid_from} onChange={(v) => set("valid_from", v)} required /></label>
            <label>Vigencia hasta *<DateInput value={f.valid_to} min={f.valid_from} onChange={(v) => set("valid_to", v)} required /></label>
            <label className="check full"><input type="checkbox" checked={f.chronic} onChange={(e) => set("chronic", e.target.checked)} /> Tratamiento prolongado (hay que renovar la receta)</label>
          </>}
        </div>

        <fieldset className="box">
          <legend>📅 Duración del tratamiento (rango de fechas de toma)</legend>
          <div className="form">
            <label>Inicio de la toma<DateInput value={f.treatment_from || ""} onChange={(v) => set("treatment_from", v)} /></label>
            <label>Fin de la toma<DateInput value={f.treatment_to || ""} min={f.treatment_from || undefined} onChange={(v) => set("treatment_to", v)} /></label>
          </div>
          <div className="row small">
            {[7, 10, 14, 30].map((d) => (
              <button type="button" key={d} className={"chip" + (treatmentLen === d ? " on" : "")} onClick={() => setTreatmentDays(d)}>{d} días</button>
            ))}
            {(f.treatment_from || f.treatment_to) && (
              <button type="button" className="chip" onClick={() => setF((x) => ({ ...x, treatment_from: "", treatment_to: "" }))}>Sin fin / limpiar</button>
            )}
          </div>
          <div className="muted small">
            {treatmentLen > 0
              ? `Duración del tratamiento: ${treatmentLen} día${treatmentLen === 1 ? "" : "s"} (del ${fmtDate(f.treatment_from!)} al ${fmtDate(f.treatment_to!)}).`
              : "Opcional: indicá desde cuándo hasta cuándo tomás este medicamento."}
          </div>
        </fieldset>

        <fieldset className="box">
          <legend>⏰ Horarios de toma</legend>
          {f.schedule.map((s, i) => (
            <div key={i} className="row small">
              <input type="time" value={s.time} onChange={(e) => setSlot(i, { time: e.target.value })} style={{ width: 120 }} aria-label={`Horario ${i + 1}`} />
              <select value={s.pills} onChange={(e) => setSlot(i, { pills: Number(e.target.value) })} style={{ width: "auto" }} aria-label={`Cantidad de la toma ${i + 1}`}>
                {(QTYS.includes(s.pills) ? QTYS : [...QTYS, s.pills].sort((a, b) => a - b)).map((q) => <option key={q} value={q}>{fmtPills(q)} {q > 1 ? "pastillas" : "pastilla"}</option>)}
              </select>
              <label className="check"><input type="checkbox" checked={s.alarm} onChange={(e) => setSlot(i, { alarm: e.target.checked })} /> ⏰ Alarma</label>
              <button type="button" className="ghost" onClick={() => set("schedule", f.schedule.filter((_, j) => j !== i))} aria-label="Quitar horario">✕</button>
            </div>
          ))}
          <div className="row">
            {f.schedule.length < 12 && <button type="button" onClick={addSlot}>＋ Horario</button>}
            <button type="button" className="chip" onClick={splitHalfHalf} title="Configura media pastilla a la mañana y media a la noche (1 pastilla por día)">½ + ½ (1/día dividida)</button>
            {f.schedule.length > 0 && <span className="small">Por día: <b>{fmtPills(perDaySched)}</b> pastilla{perDaySched === 1 ? "" : "s"}</span>}
          </div>
          <div className="row small">
            Cada <input inputMode="numeric" value={every} onChange={(e) => setEvery(e.target.value)} style={{ width: 56 }} aria-label="Cada cuántas horas" /> horas desde
            <input type="time" value={first} onChange={(e) => setFirst(e.target.value)} style={{ width: 120 }} aria-label="Primera toma" />
            <button type="button" onClick={fillEvery}>Armar horarios</button>
          </div>
          {f.schedule.length > 0 && (
            <div className="row small">
              Días:
              {WEEKDAYS.map(([d, l]) => (
                <button type="button" key={d} className={"chip" + (f.weekdays.length === 0 || f.weekdays.includes(d) ? " on" : "")} onClick={() => toggleDay(d)}>{l}</button>
              ))}
              <span className="muted">{f.weekdays.length === 0 ? "todos los días" : ""}</span>
            </div>
          )}
          <div className="muted small">Elegí cuánto tomás en cada horario (½, 1, 1½…) y si suena la alarma. {otc ? "Las alarmas suenan los días elegidos hasta que la suspendas" : "Las alarmas suenan mientras la receta está vigente"}, en los teléfonos con la app.</div>
        </fieldset>

        {!otc && (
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
        )}

        <fieldset className="box">
          <legend>💊 Stock de pastillas{otc ? " y aviso para comprar" : ""}</legend>
          <div className="row small">
            Tengo
            <input inputMode="decimal" value={count} onChange={(e) => { setCount(e.target.value); setCounted(true); }} style={{ width: 80 }} aria-label="Pastillas que quedan" placeholder="30" />
            pastillas y tomo
            {f.schedule.length
              ? <b>{fmtPills(perDaySched)}</b>
              : <input inputMode="decimal" value={f.pills_per_day || ""} onChange={(e) => set("pills_per_day", Number(e.target.value.replace(",", ".")) || 0)} style={{ width: 64 }} aria-label="Pastillas por día" placeholder="1" />}
            por día{f.schedule.length > 0 && <span className="muted"> (según los horarios)</span>}
          </div>
          <div className="row small">
            Avisarme
            <input type="number" min={0} max={120} value={f.stock_alert_days} onChange={(e) => set("stock_alert_days", Number(e.target.value))} style={{ width: 72 }} aria-label="Días antes de quedarme sin pastillas" />
            días antes de quedarme sin pastillas
          </div>
          <div className="muted small">{otc
            ? "Ese día te llega el aviso para comprar más. Cuando compres, tocá «🛒 Compré» y se suman al stock."
            : "Es un aviso aparte del de pedir receta. Cada toma se descuenta sola a su horario (o antes, si la marcás con «Tomé»). Cuando retires, tocá «✔ Retirada» y se suman al stock."}</div>
        </fieldset>

        <label>Notas<textarea rows={2} value={f.notes} onChange={(e) => set("notes", e.target.value)} /></label>
        {!otc && recetas.length > 0 && (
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
        <label>{otc ? "Subir foto del envase o del ticket (opcional)" : "Subir foto o PDF de la receta"}
          <input type="file" multiple accept="application/pdf,image/jpeg,image/png,image/webp" onChange={(e) => setFiles(Array.from(e.target.files ?? []))} />
        </label>
        {error && <div className="error" role="alert">{error}</div>}
        <div className="spread">
          <div className="row"><button className="primary" disabled={busy}>{busy ? "Guardando…" : "Guardar"}</button><button type="button" onClick={onClose}>Cancelar</button></div>
          {f.id && pickupCount > 0 && (
            <button type="button" className="ghost" disabled={busy} onClick={resetPickups} title="Borra el historial de retiros y la receta vuelve a quedar pendiente de retirar. El stock no cambia.">
              ↺ Reiniciar {otc ? "compras" : "retiros"} ({pickupCount})
            </button>
          )}
        </div>
      </form>
    </Modal>
  );
}
