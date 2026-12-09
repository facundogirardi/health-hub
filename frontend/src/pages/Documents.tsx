import { useCallback, useEffect, useState } from "react";
import { api, ApiError, CATEGORY_LABELS, fmtBytes, fmtDate, today } from "../api";
import { useApp } from "../App";
import { Modal } from "../components/Modal";
import type { Doc } from "../types";
import { DateInput } from "../components/DateInput";

const fileUrl = (personId: string, d: Doc, download = false) => `/api/persons/${personId}/documents/${d.id}/file${download ? "?download=1" : ""}`;

export function DocViewer({ personId, doc, onClose }: { personId: string; doc: Doc; onClose: () => void }) {
  return (
    <Modal title={doc.filename} onClose={onClose} wide actions={<a className="btn" href={fileUrl(personId, doc, true)}>⬇ Descargar</a>}>
      <div className="muted small" style={{ marginBottom: 8 }}>{CATEGORY_LABELS[doc.category]} · {fmtDate(doc.date)} · {fmtBytes(doc.size)}{doc.description && ` · ${doc.description}`}</div>
      {doc.content_type === "application/pdf"
        ? <iframe className="preview" src={fileUrl(personId, doc)} title={doc.filename} />
        : <div className="preview" style={{ display: "flex" }}><img className="preview-img" src={fileUrl(personId, doc)} alt={doc.filename} /></div>}
    </Modal>
  );
}

export function Documents({ personId, onChange }: { personId: string; onChange: () => void }) {
  const { meta, toast } = useApp();
  const [docs, setDocs] = useState<Doc[] | null>(null);
  const [cat, setCat] = useState("");
  const [over, setOver] = useState(false);
  const [category, setCategory] = useState("estudio");
  const [date, setDate] = useState(today());
  const [description, setDescription] = useState("");
  const [progress, setProgress] = useState("");
  const [errors, setErrors] = useState<string[]>([]);
  const [view, setView] = useState<Doc | null>(null);

  const load = useCallback(() => { api.get<Doc[]>(`/api/persons/${personId}/documents`).then(setDocs); }, [personId]);
  useEffect(load, [load]);

  const upload = async (files: File[]) => {
    const errs: string[] = [];
    let ok = 0;
    for (const [i, f] of files.entries()) {
      setProgress(`Subiendo ${i + 1} de ${files.length}: ${f.name}`);
      if (f.size > meta.max_upload_mb * 1024 * 1024) {
        errs.push(`${f.name}: supera los ${meta.max_upload_mb} MB`);
        continue;
      }
      const fd = new FormData();
      fd.append("file", f);
      fd.append("category", category);
      fd.append("date", date);
      fd.append("description", description);
      try {
        await api.post(`/api/persons/${personId}/documents`, fd);
        ok++;
      } catch (e) {
        errs.push(`${f.name}: ${e instanceof ApiError ? e.message : "error"}`);
      }
    }
    setProgress("");
    setErrors(errs);
    setDescription("");
    if (ok) toast(`${ok} ${ok === 1 ? "archivo subido" : "archivos subidos"}`);
    load();
    onChange();
  };

  const remove = async (d: Doc) => {
    if (!confirm(`¿Borrar "${d.filename}"? No se puede deshacer.`)) return;
    await api.del(`/api/persons/${personId}/documents/${d.id}`);
    toast("Documento borrado");
    load();
    onChange();
  };

  if (!docs) return <div className="center"><div className="spinner" /></div>;
  const shown = docs.filter((d) => !cat || d.category === cat);
  const total = docs.reduce((a, d) => a + d.size, 0);

  return (
    <div className="stack">
      <div className="card stack">
        <h2 style={{ margin: 0 }}>Subir estudios, recetas o informes</h2>
        <div className="form">
          <label>Categoría<select value={category} onChange={(e) => setCategory(e.target.value)}>{meta.document_categories.map((c) => <option key={c} value={c}>{CATEGORY_LABELS[c]}</option>)}</select></label>
          <label>Fecha del estudio<DateInput value={date} onChange={setDate} /></label>
          <label>Descripción (opcional)<input value={description} onChange={(e) => setDescription(e.target.value)} placeholder="Ej.: Ecografía abdominal" /></label>
        </div>
        <div
          className={"drop" + (over ? " over" : "")}
          onDragOver={(e) => { e.preventDefault(); setOver(true); }}
          onDragLeave={() => setOver(false)}
          onDrop={(e) => { e.preventDefault(); setOver(false); upload(Array.from(e.dataTransfer.files)); }}
        >
          {progress ? <div className="row" style={{ justifyContent: "center" }}><div className="spinner" />{progress}</div> : (
            <>
              <div style={{ fontSize: 28 }}>📄</div>
              <div>Arrastrá archivos acá o <label style={{ display: "inline", color: "var(--brand)", cursor: "pointer", fontSize: 15 }}>elegilos<input type="file" multiple hidden accept="application/pdf,image/jpeg,image/png,image/webp" onChange={(e) => { upload(Array.from(e.target.files ?? [])); e.target.value = ""; }} /></label></div>
              <div className="small">PDF, JPG, PNG o WEBP · hasta {meta.max_upload_mb} MB cada uno</div>
            </>
          )}
        </div>
        {errors.map((e) => <div key={e} className="error">{e}</div>)}
      </div>

      <div className="spread">
        <div className="row">
          <select value={cat} onChange={(e) => setCat(e.target.value)} style={{ width: "auto" }} aria-label="Filtrar por categoría">
            <option value="">Todas las categorías ({docs.length})</option>
            {meta.document_categories.map((c) => { const n = docs.filter((d) => d.category === c).length; return n ? <option key={c} value={c}>{CATEGORY_LABELS[c]} ({n})</option> : null; })}
          </select>
        </div>
        <span className="muted small">{docs.length} archivos · {fmtBytes(total)}</span>
      </div>

      {shown.length === 0 ? <div className="card empty">No hay documentos{cat && " en esta categoría"}.</div> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table>
            <thead><tr><th></th><th>Archivo</th><th>Categoría</th><th>Fecha</th><th className="num">Tamaño</th><th></th></tr></thead>
            <tbody>
              {shown.map((d) => (
                <tr key={d.id}>
                  <td style={{ width: 52 }}><span className={"doc-icon" + (d.content_type === "application/pdf" ? "" : " img")}>{d.content_type === "application/pdf" ? "PDF" : "IMG"}</span></td>
                  <td><button className="ghost" style={{ padding: 0, fontWeight: 600, textAlign: "left" }} onClick={() => setView(d)}>{d.filename}</button>{d.description && <div className="small muted">{d.description}</div>}{d.record_id && <div className="small muted">📎 adjunto a un registro</div>}</td>
                  <td>{CATEGORY_LABELS[d.category]}</td>
                  <td style={{ whiteSpace: "nowrap" }}>{fmtDate(d.date)}</td>
                  <td className="num">{fmtBytes(d.size)}</td>
                  <td style={{ whiteSpace: "nowrap" }}>
                    <a className="btn ghost" href={fileUrl(personId, d, true)} aria-label="Descargar">⬇</a>
                    <button className="ghost danger" onClick={() => remove(d)} aria-label="Borrar">🗑</button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {view && <DocViewer personId={personId} doc={view} onClose={() => setView(null)} />}
    </div>
  );
}
