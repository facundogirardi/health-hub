import { useState } from "react";
import { api, ApiError, fmtNum, today } from "../api";
import { useApp } from "../App";
import { Modal } from "./Modal";
import { DateInput } from "./DateInput";

// Los valores que se toman en un control: en la consulta, en la farmacia o en casa.
const FIELDS: { key: string; label: string; hint: string }[] = [
  { key: "weight_kg", label: "Peso (kg)", hint: "Ej.: 72,5" },
  { key: "height_cm", label: "Altura (cm)", hint: "Ej.: 168" },
  { key: "hr_avg", label: "Pulso (lpm)", hint: "Ej.: 68" },
  { key: "glucose_mg_dl", label: "Glucemia (mg/dL)", hint: "Ej.: 95" },
  { key: "temperature_c", label: "Temperatura (°C)", hint: "Ej.: 36,5" },
  { key: "spo2", label: "Saturación (%)", hint: "Ej.: 98" },
];

const num = (s: string) => Number(s.trim().replace(",", "."));

/** Carga rápida de un control: presión, peso, altura y el resto en un solo paso. */
export function CheckupModal({ personId, heightCm, onClose, onDone }: { personId: string; heightCm: number; onClose: () => void; onDone: () => void }) {
  const { meta, toast } = useApp();
  const [date, setDate] = useState(today());
  const [vals, setVals] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const set = (k: string, v: string) => setVals({ ...vals, [k]: v });

  const weight = num(vals.weight_kg ?? "");
  const height = vals.height_cm ? num(vals.height_cm) : heightCm;
  const bmi = weight > 0 && height > 0 ? weight / (height / 100) ** 2 : 0;

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    const values: Record<string, number> = {};
    for (const [k, v] of Object.entries(vals)) {
      if (!v.trim()) continue;
      const n = num(v);
      const t = meta.metric_types.find((m) => m.key === k);
      if (!Number.isFinite(n) || (t && (n < t.min || n > t.max))) return setError(`${t?.label ?? k}: el valor tiene que estar entre ${t?.min} y ${t?.max} ${t?.unit ?? ""}`);
      values[k] = n;
    }
    if (("bp_sys" in values) !== ("bp_dia" in values)) return setError("Para la presión cargá los dos valores: máxima y mínima.");
    if (!Object.keys(values).length) return setError("Cargá al menos un valor.");
    setBusy(true);
    try {
      await api.post(`/api/persons/${personId}/metrics`, { date, values });
      toast("Control guardado");
      onDone();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "No se pudo guardar");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal title="Cargar control" onClose={onClose}>
      <form onSubmit={save} className="stack">
        <p className="muted small" style={{ margin: 0 }}>Completá solo lo que mediste. Queda en Métricas y en la Evolución.</p>
        <label style={{ maxWidth: 220 }}>Fecha<DateInput value={date} max={today()} onChange={setDate} required /></label>
        <fieldset className="bp">
          <legend>Presión arterial (mmHg)</legend>
          <input inputMode="numeric" aria-label="Máxima (sistólica)" placeholder="Máx. 120" value={vals.bp_sys ?? ""} onChange={(e) => set("bp_sys", e.target.value)} autoFocus />
          <span>/</span>
          <input inputMode="numeric" aria-label="Mínima (diastólica)" placeholder="Mín. 80" value={vals.bp_dia ?? ""} onChange={(e) => set("bp_dia", e.target.value)} />
        </fieldset>
        <div className="form">
          {FIELDS.map((f) => (
            <label key={f.key}>{f.label}<input inputMode="decimal" placeholder={f.hint} value={vals[f.key] ?? ""} onChange={(e) => set(f.key, e.target.value)} /></label>
          ))}
        </div>
        {bmi > 0 && <div className="muted small">IMC con estos datos: <b>{fmtNum(bmi, 1)}</b>{!vals.height_cm && ` (altura de la ficha: ${heightCm} cm)`}</div>}
        {error && <div className="error" role="alert">{error}</div>}
        <div className="row"><button className="primary" disabled={busy}>{busy ? "Guardando…" : "Guardar control"}</button><button type="button" onClick={onClose}>Cancelar</button></div>
      </form>
    </Modal>
  );
}
