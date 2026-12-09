import { useCallback, useEffect, useMemo, useState } from "react";
import { api, ApiError, CATEGORY_LABELS, fmtDate, RECORD_LABELS, today } from "../api";
import { useApp } from "../App";
import { Modal } from "../components/Modal";
import type { Doc, HealthRecord } from "../types";
import { DocViewer } from "./Documents";
import { DateInput } from "../components/DateInput";

type Draft = Omit<HealthRecord, "id" | "person_id" | "created_at"> & { id?: string };

const blank = (): Draft => ({ date: today(), type: "consulta", title: "", professional: "", specialty: "", institution: "", diagnosis: "", notes: "", tags: [], document_ids: [] });

export function Records({ personId, onChange, startNew }: { personId: string; onChange: () => void; startNew?: boolean }) {
  const { meta, toast } = useApp();
  const [records, setRecords] = useState<HealthRecord[] | null>(null);
  const [docs, setDocs] = useState<Doc[]>([]);
  const [q, setQ] = useState("");
  const [type, setType] = useState("");
  const [edit, setEdit] = useState<Draft | null>(startNew ? blank() : null);
  const [view, setView] = useState<Doc | null>(null);

  const load = useCallback(async () => {
    const [r, d] = await Promise.all([api.get<HealthRecord[]>(`/api/persons/${personId}/records`), api.get<Doc[]>(`/api/persons/${personId}/documents`)]);
    setRecords(r);
    setDocs(d);
  }, [personId]);
  useEffect(() => { load(); }, [load]);

  const filtered = useMemo(() => {
    const t = q.toLowerCase();
    return (records ?? []).filter((r) => (!type || r.type === type) && (!t || [r.title, r.professional, r.institution, r.diagnosis, r.notes, r.specialty, ...(r.tags ?? [])].join(" ").toLowerCase().includes(t)));
  }, [records, q, type]);

  const remove = async (r: HealthRecord) => {
    if (!confirm(`¿Borrar "${r.title}"? Los documentos adjuntos no se borran.`)) return;
    await api.del(`/api/persons/${personId}/records/${r.id}`);
    toast("Registro borrado");
    load();
    onChange();
  };

  if (!records) return <div className="center"><div className="spinner" /></div>;
  const docById = new Map(docs.map((d) => [d.id, d]));

  return (
    <div className="stack">
      <div className="spread">
        <div className="row" style={{ flex: 1 }}>
          <input placeholder="Buscar por título, médico, diagnóstico, etiqueta…" value={q} onChange={(e) => setQ(e.target.value)} style={{ maxWidth: 380 }} aria-label="Buscar" />
          <select value={type} onChange={(e) => setType(e.target.value)} style={{ width: "auto" }} aria-label="Tipo">
            <option value="">Todos los tipos</option>
            {meta.record_types.map((t) => <option key={t} value={t}>{RECORD_LABELS[t]}</option>)}
          </select>
        </div>
        <button className="primary" onClick={() => setEdit(blank())}>＋ Nuevo registro</button>
      </div>

      {filtered.length === 0 ? (
        <div className="card empty">{records.length ? "Ningún registro coincide con la búsqueda." : "Todavía no hay registros. Cargá consultas, estudios, vacunas, cirugías…"}</div>
      ) : (
        <ul className="timeline">
          {filtered.map((r) => (
            <li key={r.id}>
              <div className="date">{fmtDate(r.date)}</div>
              <div>
                <div className="type">{RECORD_LABELS[r.type] ?? r.type}{r.specialty && ` · ${r.specialty}`}</div>
                <h3>{r.title}</h3>
                <div className="small muted">{[r.professional, r.institution].filter(Boolean).join(" · ")}</div>
                {r.diagnosis && <div className="small" style={{ marginTop: 6 }}><b>Diagnóstico:</b> {r.diagnosis}</div>}
                {r.notes && <div className="small" style={{ marginTop: 6, whiteSpace: "pre-wrap" }}>{r.notes}</div>}
                <div className="chips" style={{ marginTop: 8 }}>
                  {(r.tags ?? []).map((t) => <span className="chip" key={t}>#{t}</span>)}
                  {(r.document_ids ?? []).map((id) => docById.get(id)).filter(Boolean).map((d) => (
                    <button key={d!.id} className="chip" onClick={() => setView(d!)}>📎 {d!.filename}</button>
                  ))}
                </div>
              </div>
              <div className="row" style={{ alignItems: "flex-start" }}>
                <button className="ghost" onClick={() => setEdit({ ...r })} aria-label="Editar">✎</button>
                <button className="ghost danger" onClick={() => remove(r)} aria-label="Borrar">🗑</button>
              </div>
            </li>
          ))}
        </ul>
      )}
      {edit && <RecordEditor personId={personId} draft={edit} docs={docs} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); load(); onChange(); }} />}
      {view && <DocViewer personId={personId} doc={view} onClose={() => setView(null)} />}
    </div>
  );
}

function RecordEditor({ personId, draft, docs, onClose, onSaved }: { personId: string; draft: Draft; docs: Doc[]; onClose: () => void; onSaved: () => void }) {
  const { meta, toast } = useApp();
  const [f, setF] = useState<Draft>(draft);
  const [files, setFiles] = useState<File[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setF((x) => ({ ...x, [k]: v }));

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const { id, ...body } = f;
      const rec = id
        ? await api.put<HealthRecord>(`/api/persons/${personId}/records/${id}`, { ...body, tags: (f.tags ?? []).map((t) => t.trim()).filter(Boolean) })
        : await api.post<HealthRecord>(`/api/persons/${personId}/records`, { ...body, tags: (f.tags ?? []).map((t) => t.trim()).filter(Boolean) });
      for (const file of files) {
        const fd = new FormData();
        fd.append("file", file);
        fd.append("record_id", rec.id);
        fd.append("date", f.date);
        fd.append("category", ["laboratorio", "imagen", "receta"].includes(f.type) ? f.type : f.type === "vacuna" ? "vacunas" : "estudio");
        await api.post(`/api/persons/${personId}/documents`, fd);
      }
      toast("Registro guardado");
      onSaved();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Error");
    } finally {
      setBusy(false);
    }
  };

  const toggleDoc = (id: string) => set("document_ids", (f.document_ids ?? []).includes(id) ? (f.document_ids ?? []).filter((x) => x !== id) : [...(f.document_ids ?? []), id]);

  return (
    <Modal title={f.id ? "Editar registro" : "Nuevo registro"} onClose={onClose}>
      <form onSubmit={save} className="stack">
        <div className="form">
          <label>Fecha *<DateInput value={f.date} onChange={(v) => set("date", v)} required /></label>
          <label>Tipo *<select value={f.type} onChange={(e) => set("type", e.target.value)}>{meta.record_types.map((t) => <option key={t} value={t}>{RECORD_LABELS[t]}</option>)}</select></label>
          <label className="full">Título *<input value={f.title} onChange={(e) => set("title", e.target.value)} required placeholder="Ej.: Control anual, Hemograma completo, Vacuna antigripal" /></label>
          <label>Profesional<input value={f.professional} onChange={(e) => set("professional", e.target.value)} /></label>
          <label>Especialidad<input value={f.specialty} onChange={(e) => set("specialty", e.target.value)} /></label>
          <label className="full">Institución<input value={f.institution} onChange={(e) => set("institution", e.target.value)} /></label>
          <label className="full">Diagnóstico<input value={f.diagnosis} onChange={(e) => set("diagnosis", e.target.value)} /></label>
          <label className="full">Notas / indicaciones<textarea rows={4} value={f.notes} onChange={(e) => set("notes", e.target.value)} /></label>
          <label className="full">Etiquetas<input value={(f.tags ?? []).join(", ")} onChange={(e) => set("tags", e.target.value.split(",").map((s) => s.trimStart()))} placeholder="control, cardiología" /></label>
        </div>
        {docs.length > 0 && (
          <div>
            <div className="small muted" style={{ marginBottom: 6 }}>Adjuntar documentos ya cargados</div>
            <div className="chips">
              {docs.slice(0, 40).map((d) => (
                <button type="button" key={d.id} className="chip" style={(f.document_ids ?? []).includes(d.id) ? { borderColor: "var(--brand)", fontWeight: 600 } : {}} onClick={() => toggleDoc(d.id)}>
                  {(f.document_ids ?? []).includes(d.id) ? "✓ " : ""}{d.filename} <span className="muted">· {CATEGORY_LABELS[d.category]}</span>
                </button>
              ))}
            </div>
          </div>
        )}
        <label>Subir archivos nuevos (PDF o imagen)
          <input type="file" multiple accept="application/pdf,image/jpeg,image/png,image/webp" onChange={(e) => setFiles(Array.from(e.target.files ?? []))} />
        </label>
        {error && <div className="error" role="alert">{error}</div>}
        <div className="row"><button className="primary" disabled={busy}>{busy ? "Guardando…" : "Guardar"}</button><button type="button" onClick={onClose}>Cancelar</button></div>
      </form>
    </Modal>
  );
}
