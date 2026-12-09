import { useState } from "react";
import { api, ApiError, today } from "../api";
import { COLORS, useApp } from "../App";
import type { Contact, Medication, Person } from "../types";
import { DateInput } from "../components/DateInput";

const RELATIONS = ["yo", "pareja", "hijo/a", "madre", "padre", "hermano/a", "abuelo/a", "otro"];
const BLOOD = ["", "0+", "0-", "A+", "A-", "B+", "B-", "AB+", "AB-"];

const empty = {
  name: "", relation: "yo", birth_date: "", sex: "", blood_type: "", document_id: "", insurance: "", insurance_id: "",
  height_cm: 0, allergies: [] as string[], conditions: [] as string[], medications: [] as Medication[], contacts: [] as Contact[], notes: "", color: "",
};

type Form = typeof empty;

const fromPerson = (p: Person): Form => ({
  name: p.name, relation: p.relation, birth_date: p.birth_date, sex: p.sex, blood_type: p.blood_type, document_id: p.document_id,
  insurance: p.insurance, insurance_id: p.insurance_id, height_cm: p.height_cm, allergies: p.allergies ?? [], conditions: p.conditions ?? [],
  medications: p.medications ?? [], contacts: p.contacts ?? [], notes: p.notes, color: p.color,
});

function ListField({ label, value, onChange, placeholder }: { label: string; value: string[]; onChange: (v: string[]) => void; placeholder: string }) {
  return (
    <label className="full">{label}
      <input value={value.join(", ")} placeholder={placeholder} onChange={(e) => onChange(e.target.value.split(",").map((s) => s.trimStart()))} />
      <span className="small">Separadas por coma</span>
    </label>
  );
}

export function PersonForm({ person, onSaved, onCancel }: { person?: Person; onSaved?: (p: Person) => void; onCancel?: () => void }) {
  const { reloadPersons, go, toast, persons } = useApp();
  const [f, setF] = useState<Form>(person ? fromPerson(person) : { ...empty, relation: persons.length ? "hijo/a" : "yo", color: COLORS[persons.length % COLORS.length] });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const set = <K extends keyof Form>(k: K, v: Form[K]) => setF((x) => ({ ...x, [k]: v }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    const body = {
      ...f,
      height_cm: Number(f.height_cm) || 0,
      allergies: f.allergies.map((s) => s.trim()).filter(Boolean),
      conditions: f.conditions.map((s) => s.trim()).filter(Boolean),
      medications: f.medications.filter((m) => m.name.trim()),
      contacts: f.contacts.filter((c) => c.name.trim()),
    };
    try {
      const p = person ? await api.put<Person>(`/api/persons/${person.id}`, body) : await api.post<Person>("/api/persons", body);
      await reloadPersons();
      toast(person ? "Datos guardados" : `${p.name} agregada/o`);
      if (onSaved) onSaved(p);
      else go(`/p/${p.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="stack">
      {!person && <div><h1>Agregar persona</h1><p className="muted">Puede ser para vos o para alguien que cuidás. Solo el nombre es obligatorio.</p></div>}
      <div className="card form">
        <label>Nombre y apellido *<input value={f.name} onChange={(e) => set("name", e.target.value)} required maxLength={80} /></label>
        <label>Relación
          <select value={f.relation} onChange={(e) => set("relation", e.target.value)}>{RELATIONS.map((r) => <option key={r}>{r}</option>)}</select>
        </label>
        <label>Fecha de nacimiento<DateInput value={f.birth_date} max={today()} onChange={(v) => set("birth_date", v)} /></label>
        <label>Sexo
          <select value={f.sex} onChange={(e) => set("sex", e.target.value)}><option value="">—</option><option>femenino</option><option>masculino</option><option>otro</option></select>
        </label>
        <label>Grupo sanguíneo
          <select value={f.blood_type} onChange={(e) => set("blood_type", e.target.value)}>{BLOOD.map((b) => <option key={b} value={b}>{b || "—"}</option>)}</select>
        </label>
        <label>Altura (cm)<input type="number" min={0} max={260} value={f.height_cm || ""} onChange={(e) => set("height_cm", Number(e.target.value))} /></label>
        <label>DNI<input value={f.document_id} onChange={(e) => set("document_id", e.target.value)} /></label>
        <label>Obra social / prepaga<input value={f.insurance} onChange={(e) => set("insurance", e.target.value)} /></label>
        <label>N.º de afiliado<input value={f.insurance_id} onChange={(e) => set("insurance_id", e.target.value)} /></label>
        <label>Color
          <div className="row">{COLORS.map((c) => (
            <button type="button" key={c} onClick={() => set("color", c)} aria-label={`Color ${c}`} style={{ width: 26, height: 26, padding: 0, borderRadius: "50%", background: c, outline: f.color === c ? "2px solid var(--text-primary)" : "none", outlineOffset: 2 }} />
          ))}</div>
        </label>
        <ListField label="Alergias" value={f.allergies} onChange={(v) => set("allergies", v)} placeholder="Penicilina, maní…" />
        <ListField label="Condiciones / antecedentes" value={f.conditions} onChange={(v) => set("conditions", v)} placeholder="Hipertensión, asma…" />
      </div>

      <div className="card stack">
        <div className="spread"><h2 style={{ margin: 0 }}>Medicación habitual</h2><button type="button" onClick={() => set("medications", [...f.medications, { name: "", dose: "", notes: "" }])}>＋ Agregar</button></div>
        {f.medications.length === 0 && <span className="muted small">Sin medicación cargada.</span>}
        {f.medications.map((m, i) => (
          <div key={i} className="form">
            <input placeholder="Medicamento" value={m.name} onChange={(e) => set("medications", f.medications.map((x, j) => j === i ? { ...x, name: e.target.value } : x))} />
            <input placeholder="Dosis (ej. 10 mg cada 12 h)" value={m.dose} onChange={(e) => set("medications", f.medications.map((x, j) => j === i ? { ...x, dose: e.target.value } : x))} />
            <div className="row"><input placeholder="Notas" value={m.notes} onChange={(e) => set("medications", f.medications.map((x, j) => j === i ? { ...x, notes: e.target.value } : x))} style={{ flex: 1, width: "auto" }} /><button type="button" className="ghost danger" onClick={() => set("medications", f.medications.filter((_, j) => j !== i))} aria-label="Quitar">✕</button></div>
          </div>
        ))}
      </div>

      <div className="card stack">
        <div className="spread"><h2 style={{ margin: 0 }}>Contactos de emergencia</h2><button type="button" onClick={() => set("contacts", [...f.contacts, { name: "", relation: "", phone: "" }])}>＋ Agregar</button></div>
        {f.contacts.map((c, i) => (
          <div key={i} className="form">
            <input placeholder="Nombre" value={c.name} onChange={(e) => set("contacts", f.contacts.map((x, j) => j === i ? { ...x, name: e.target.value } : x))} />
            <input placeholder="Relación" value={c.relation} onChange={(e) => set("contacts", f.contacts.map((x, j) => j === i ? { ...x, relation: e.target.value } : x))} />
            <div className="row"><input placeholder="Teléfono" type="tel" value={c.phone} onChange={(e) => set("contacts", f.contacts.map((x, j) => j === i ? { ...x, phone: e.target.value } : x))} style={{ flex: 1, width: "auto" }} /><button type="button" className="ghost danger" onClick={() => set("contacts", f.contacts.filter((_, j) => j !== i))} aria-label="Quitar">✕</button></div>
          </div>
        ))}
      </div>

      <div className="card"><label>Notas<textarea rows={4} value={f.notes} onChange={(e) => set("notes", e.target.value)} maxLength={4000} /></label></div>
      {error && <div className="error" role="alert">{error}</div>}
      <div className="row">
        <button className="primary" disabled={busy}>{busy ? "Guardando…" : person ? "Guardar cambios" : "Agregar"}</button>
        <button type="button" onClick={() => (onCancel ? onCancel() : history.back())}>Cancelar</button>
      </div>
    </form>
  );
}
