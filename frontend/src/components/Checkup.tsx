import { useState } from "react";
import { api, ApiError, fmtNum, today } from "../api";
import { useApp } from "../App";
import { Modal } from "./Modal";
import { DateInput } from "./DateInput";

// Lo que se puede cargar a mano. Primero se elige qué (peso, presión…) y después se muestran solo esos campos.
type Kind = { id: string; label: string; icon: string; fields: { key: string; label: string; hint: string }[] };

export const KINDS: Kind[] = [
  { id: "bp", label: "Presión", icon: "🩺", fields: [{ key: "bp_sys", label: "Máxima (sistólica)", hint: "120" }, { key: "bp_dia", label: "Mínima (diastólica)", hint: "80" }] },
  { id: "weight_kg", label: "Peso", icon: "⚖️", fields: [{ key: "weight_kg", label: "Peso (kg)", hint: "72,5" }] },
  { id: "glucose_mg_dl", label: "Glucemia", icon: "🩸", fields: [{ key: "glucose_mg_dl", label: "Glucemia (mg/dL)", hint: "95" }] },
  { id: "hr_avg", label: "Pulso", icon: "❤️", fields: [{ key: "hr_avg", label: "Pulso (lpm)", hint: "68" }] },
  { id: "temperature_c", label: "Temperatura", icon: "🌡️", fields: [{ key: "temperature_c", label: "Temperatura (°C)", hint: "36,5" }] },
  { id: "spo2", label: "Saturación", icon: "🫁", fields: [{ key: "spo2", label: "Saturación (%)", hint: "98" }] },
  { id: "height_cm", label: "Altura", icon: "📏", fields: [{ key: "height_cm", label: "Altura (cm)", hint: "168" }] },
];

const num = (s: string) => Number(s.trim().replace(",", "."));

/** Carga de un control en dos pasos: primero qué se midió, después solo esos valores. */
export function CheckupModal({ personId, heightCm, initial, onClose, onDone }: { personId: string; heightCm: number; initial?: string; onClose: () => void; onDone: () => void }) {
  const { meta, toast } = useApp();
  const [date, setDate] = useState(today());
  const [sel, setSel] = useState<string[]>(initial ? [initial] : []);
  const [vals, setVals] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const set = (k: string, v: string) => setVals({ ...vals, [k]: v });

  // Las métricas del catálogo que no tienen botón propio (pasos, sueño…) van como "otros".
  const known = new Set(KINDS.flatMap((k) => k.fields.map((f) => f.key)));
  const kinds: Kind[] = [
    ...KINDS,
    ...meta.metric_types.filter((t) => !known.has(t.key)).map((t) => ({ id: t.key, label: t.label, icon: "📊", fields: [{ key: t.key, label: `${t.label} (${t.unit})`, hint: `${t.min}–${t.max}` }] })),
  ];
  const chosen = sel.map((id) => kinds.find((k) => k.id === id)!).filter(Boolean);
  const rest = kinds.filter((k) => !sel.includes(k.id));
  const add = (id: string) => { setSel([...sel, id]); setError(""); };
  const drop = (k: Kind) => {
    setSel(sel.filter((x) => x !== k.id));
    setVals(Object.fromEntries(Object.entries(vals).filter(([key]) => !k.fields.some((f) => f.key === key))));
  };

  const weight = num(vals.weight_kg ?? "");
  const height = vals.height_cm ? num(vals.height_cm) : heightCm;
  const bmi = weight > 0 && height > 0 ? weight / (height / 100) ** 2 : 0;

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    const values: Record<string, number> = {};
    for (const k of chosen) for (const f of k.fields) {
      const v = vals[f.key] ?? "";
      if (!v.trim()) continue;
      const n = num(v);
      const t = meta.metric_types.find((m) => m.key === f.key);
      if (!Number.isFinite(n) || (t && (n < t.min || n > t.max))) return setError(`${t?.label ?? f.label}: el valor tiene que estar entre ${t?.min} y ${t?.max} ${t?.unit ?? ""}`);
      values[f.key] = n;
    }
    if (("bp_sys" in values) !== ("bp_dia" in values)) return setError("Para la presión cargá los dos valores: máxima y mínima.");
    if (!Object.keys(values).length) return setError("Cargá al menos un valor.");
    setBusy(true);
    try {
      await api.post(`/api/persons/${personId}/metrics`, { date, values });
      toast("Valores guardados");
      onDone();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "No se pudo guardar");
    } finally {
      setBusy(false);
    }
  };

  if (!sel.length) {
    return (
      <Modal title="¿Qué querés cargar?" onClose={onClose}>
        <div className="stack">
          <div className="kind-grid">
            {KINDS.map((k) => <button type="button" key={k.id} className="kind" onClick={() => add(k.id)}><span className="ic">{k.icon}</span>{k.label}</button>)}
          </div>
          {kinds.length > KINDS.length && (
            <div>
              <div className="small muted" style={{ marginBottom: 6 }}>Otros valores</div>
              <div className="chips">{kinds.slice(KINDS.length).map((k) => <button type="button" key={k.id} className="chip" onClick={() => add(k.id)}>{k.label}</button>)}</div>
            </div>
          )}
          <div className="row"><button type="button" onClick={onClose}>Cancelar</button></div>
        </div>
      </Modal>
    );
  }

  return (
    <Modal title={chosen.length === 1 ? `Cargar ${chosen[0].label.toLowerCase()}` : "Cargar control"} onClose={onClose}>
      <form onSubmit={save} className="stack">
        <label style={{ maxWidth: 220 }}>Fecha<DateInput value={date} max={today()} onChange={setDate} required /></label>
        {chosen.map((k, i) => (
          <fieldset key={k.id} className="kind-fields">
            <legend>{k.icon} {k.label}<button type="button" className="ghost small" onClick={() => drop(k)} aria-label={`Quitar ${k.label}`}>✕</button></legend>
            <div className="row">
              {k.fields.map((f, j) => (
                <label key={f.key} style={{ flex: 1, minWidth: 140 }}>{f.label}
                  <input inputMode="decimal" placeholder={`Ej.: ${f.hint}`} value={vals[f.key] ?? ""} onChange={(e) => set(f.key, e.target.value)} autoFocus={i === chosen.length - 1 && j === 0} />
                </label>
              ))}
            </div>
          </fieldset>
        ))}
        {bmi > 0 && <div className="muted small">IMC con estos datos: <b>{fmtNum(bmi, 1)}</b>{!vals.height_cm && ` (altura de la ficha: ${heightCm} cm)`}</div>}
        {rest.length > 0 && (
          <div>
            <div className="small muted" style={{ marginBottom: 6 }}>¿Mediste algo más el mismo día?</div>
            <div className="chips">{rest.map((k) => <button type="button" key={k.id} className="chip" onClick={() => add(k.id)}>＋ {k.label}</button>)}</div>
          </div>
        )}
        {error && <div className="error" role="alert">{error}</div>}
        <div className="row"><button className="primary" disabled={busy}>{busy ? "Guardando…" : "Guardar"}</button><button type="button" onClick={onClose}>Cancelar</button></div>
      </form>
    </Modal>
  );
}

/** Accesos rápidos redondos: un toque y se abre el formulario de ese valor. */
export function QuickAdd({ onPick }: { onPick: (kind?: string) => void }) {
  return (
    <div className="quick-add" role="group" aria-label="¿Qué querés cargar?">
      {KINDS.slice(0, 6).map((k) => <button key={k.id} onClick={() => onPick(k.id)}><span className="ic">{k.icon}</span>{k.label}</button>)}
      <button onClick={() => onPick()}><span className="ic">＋</span>Otro</button>
    </div>
  );
}
