import { useCallback, useEffect, useState } from "react";
import { CheckupModal, QuickAdd } from "../components/Checkup";
import { Evolution } from "./Evolution";
import { api, fmtBytes, fmtDate, fmtNum, RECORD_LABELS } from "../api";
import { personColor, useApp } from "../App";
import type { Overview } from "../types";
import { Records } from "./Records";
import { isOTC, Prescriptions, remindText, rxName, stockText } from "./Prescriptions";
import { Documents } from "./Documents";
import { Pills } from "./Pills";
import { Metrics } from "./Metrics";
import { Sharing } from "./Sharing";
import { TodayDoses } from "../components/TodayDoses";
import { PersonForm } from "./PersonForm";

const TABS: [string, string][] = [
  ["resumen", "Resumen"], ["evolucion", "Evolución"], ["historia", "Historia clínica"], ["recetas", "Medicamentos"], ["pastillas", "Pastillas"], ["documentos", "Estudios y PDFs"], ["metricas", "Métricas"], ["datos", "Datos personales"], ["compartir", "Compartir"],
];

export function PersonPage({ id, tab, action }: { id: string; tab: string; action?: string }) {
  const { persons, go } = useApp();
  const [ov, setOv] = useState<Overview | null>(null);
  const [error, setError] = useState("");
  const load = useCallback(() => {
    api.get<Overview>(`/api/persons/${id}/overview`).then(setOv).catch((e) => setError(e.message));
  }, [id]);
  useEffect(load, [load]);

  if (error) return <div className="card empty">{error}</div>;
  if (!ov) return <div className="center"><div className="spinner" /></div>;
  const p = ov.person;
  const idx = persons.findIndex((x) => x.id === p.id);

  return (
    <div>
      <div className="spread">
        <div className="row">
          <span className="avatar" style={{ background: personColor(p, idx), width: 52, height: 52, fontSize: 22 }}>{p.name.slice(0, 1).toUpperCase()}</span>
          <div>
            <h1>{p.name}</h1>
            <div className="muted small">
              {[p.relation, ov.age_years !== null && `${ov.age_years} años`, p.blood_type && `Grupo ${p.blood_type}`, p.insurance && `${p.insurance}${p.insurance_id ? " · " + p.insurance_id : ""}`].filter(Boolean).join(" · ")}
            </div>
          </div>
        </div>
      </div>
      <nav className="tabs" role="tablist">
        {TABS.map(([k, label]) => (
          <button key={k} role="tab" aria-selected={tab === k} className={tab === k ? "active" : ""} onClick={() => go(`/p/${id}/${k}`)}>{label}</button>
        ))}
      </nav>
      {tab === "resumen" && <Summary ov={ov} onChange={load} />}
      {tab === "evolucion" && <Evolution person={p} />}
      {tab === "historia" && <Records personId={id} onChange={load} startNew={action === "nuevo"} />}
      {tab === "recetas" && <Prescriptions key={action ?? ""} personId={id} onChange={load} startNew={action === "nueva" ? "receta" : action === "venta-libre" ? "venta_libre" : undefined} />}
      {tab === "pastillas" && <Pills personId={id} onChange={load} onOpenRecetas={() => go(`/p/${id}/recetas/nueva`)} onOpenOTC={() => go(`/p/${id}/recetas/venta-libre`)} />}
      {tab === "documentos" && <Documents personId={id} onChange={load} />}
      {tab === "metricas" && <Metrics person={p} />}
      {tab === "datos" && <PersonForm person={p} onSaved={() => { load(); go(`/p/${id}`); }} onCancel={() => go(`/p/${id}`)} />}
      {tab === "compartir" && <Sharing person={p} />}
    </div>
  );
}

function Summary({ ov, onChange }: { ov: Overview; onChange: () => void }) {
  const { meta, go } = useApp();
  const [checkup, setCheckup] = useState<{ kind?: string } | null>(null);
  const p = ov.person;
  const stat = (k: string) => ov.metric_stats.find((s) => s.metric === k);
  const steps = stat("steps"), weight = stat("weight_kg"), hr = stat("hr_avg"), sys = stat("bp_sys"), dia = stat("bp_dia");
  const typeOf = (k: string) => meta.metric_types.find((t) => t.key === k);

  return (
    <div className="stack">
      <TodayDoses personId={p.id} onChange={onChange} />
      <div className="card">
        <h2>¿Qué querés cargar?</h2>
        <QuickAdd onPick={(kind) => setCheckup({ kind })} />
      </div>
      <div className="quick">
        <button onClick={() => go(`/p/${p.id}/documentos`)}>📎 Adjuntar PDF o estudio</button>
        <button onClick={() => go(`/p/${p.id}/historia/nuevo`)}>📝 Nueva consulta o registro</button>
        <button onClick={() => go(`/p/${p.id}/recetas/nueva`)}>📝 Cargar medicamento</button>
        <button onClick={() => go(`/p/${p.id}/recetas/venta-libre`)}>🛒 Venta libre</button>
        <button onClick={() => go(`/p/${p.id}/pastillas`)}>💊 Control de pastillas</button>
        <button onClick={() => go(`/p/${p.id}/evolucion`)}>📈 Ver evolución</button>
      </div>
      {checkup && <CheckupModal personId={p.id} heightCm={p.height_cm} initial={checkup.kind} onClose={() => setCheckup(null)} onDone={() => { setCheckup(null); onChange(); }} />}
      {(p.allergies?.length ?? 0) > 0 && (
        <div className="notice" style={{ borderColor: "var(--danger)" }} role="note">
          <b style={{ color: "var(--danger)" }}>⚠ Alergias:</b> {p.allergies!.join(", ")}
        </div>
      )}
      {ov.prescriptions.filter((x) => x.remind_due).map((x) => (
        <div key={x.id} className="notice" style={{ borderColor: "var(--warn)" }} role="note">
          <b style={{ color: "var(--warn)" }}>🔔 {rxName(x)}:</b> {remindText(x)} · <a href={`#/p/${p.id}/recetas`}>Ver medicamentos</a>
        </div>
      ))}
      {ov.prescriptions.filter((x) => x.chronic && x.picked_up && x.needs_renewal).map((x) => (
        <div key={"nr" + x.id} className="notice alert-chronic" role="alert">
          <b>⚠ {rxName(x)} (crónico):</b> Ya retiraste esta receta y no tenés cargada una próxima (vence el {fmtDate(x.valid_to)}). · <a href={`#/p/${p.id}/recetas`}>Renovar</a>
        </div>
      ))}
      {ov.prescriptions.filter((x) => x.stock_due).map((x) => (
        <div key={"s" + x.id} className="notice" style={{ borderColor: "var(--danger)" }} role="alert">
          <b style={{ color: "var(--danger)" }}>💊 {rxName(x)}:</b> {stockText(x)} · <a href={`#/p/${p.id}/pastillas`}>Control de pastillas</a>
        </div>
      ))}
      <div className="tiles">
        <div className="tile"><div className="k">Registros clínicos</div><div className="v">{ov.record_count}</div><div className="d">{Object.entries(ov.records_by_type).map(([k, n]) => `${n} ${RECORD_LABELS[k]?.toLowerCase() ?? k}`).slice(0, 3).join(" · ") || "—"}</div></div>
        <div className="tile"><div className="k">Estudios y PDFs</div><div className="v">{ov.document_count}</div><div className="d">{fmtBytes(ov.document_bytes)}</div></div>
        {steps || !(sys && dia) ? (
          <div className="tile"><div className="k">Pasos (promedio 7 días)</div><div className="v">{steps ? fmtNum(steps.avg_7d) : "—"}</div><div className="d">{steps ? `30 días: ${fmtNum(steps.avg_30d)}` : "Importá Google Fit"}</div></div>
        ) : (
          <div className="tile"><div className="k">Presión (última)</div><div className="v">{fmtNum(sys.last)}/{fmtNum(dia.last)}</div><div className="d">mmHg · {fmtDate(sys.last_date)}</div></div>
        )}
        <div className="tile"><div className="k">Peso</div><div className="v">{weight ? `${fmtNum(weight.last, 1)} kg` : "—"}</div><div className="d">{ov.bmi ? `IMC ${fmtNum(ov.bmi, 1)}` : weight ? fmtDate(weight.last_date) : "Sin datos"}</div></div>
        <div className="tile"><div className="k">FC media (30 días)</div><div className="v">{hr ? `${fmtNum(hr.avg_30d)} lpm` : "—"}</div><div className="d">{hr ? `mín ${fmtNum(hr.min)} · máx ${fmtNum(hr.max)}` : "Sin datos"}</div></div>
      </div>

      <div className="grid2">
        <div className="card">
          <h2>Ficha médica</h2>
          <dl className="kv">
            <dt>Grupo sanguíneo</dt><dd>{p.blood_type ? <b>{p.blood_type}</b> : <a href={`#/p/${p.id}/datos`}>Completar</a>}</dd>
            <dt>Condiciones</dt><dd>{p.conditions?.length ? p.conditions.join(", ") : "—"}</dd>
            <dt>Medicación</dt><dd>{p.medications?.length ? p.medications.map((m) => <div key={m.name}><b>{m.name}</b> {m.dose}{m.notes && <span className="muted"> · {m.notes}</span>}</div>) : "—"}</dd>
            <dt>Medicamentos</dt><dd>{ov.prescriptions.length ? ov.prescriptions.map((x) => <div key={x.id}><b>{rxName(x)}</b> {x.dose}{x.alarms.length > 0 && <span className="muted"> · ⏰ {x.alarms.join(", ")}</span>}<span className="muted small"> · {isOTC(x) ? "venta libre" : `hasta ${fmtDate(x.valid_to)}`}{!isOTC(x) && !x.picked_up && " · sin retirar"}</span></div>) : <a href={`#/p/${p.id}/recetas/nueva`}>Cargar</a>}</dd>
            <dt>Altura</dt><dd>{p.height_cm ? `${p.height_cm} cm` : "—"}</dd>
            <dt>DNI</dt><dd>{p.document_id || "—"}</dd>
            <dt>Emergencias</dt><dd>{p.contacts?.length ? p.contacts.map((c) => <div key={c.name}>{c.name} {c.relation && <span className="muted">({c.relation})</span>} {c.phone && <a href={`tel:${c.phone}`}>{c.phone}</a>}</div>) : "—"}</dd>
          </dl>
          {p.notes && <p className="small" style={{ whiteSpace: "pre-wrap" }}>{p.notes}</p>}
        </div>
        <div className="card">
          <div className="spread"><h2>Últimos registros</h2><a href={`#/p/${p.id}/historia`} className="small">Ver todo</a></div>
          {ov.recent_records.length === 0 ? <p className="muted small">Sin registros todavía.</p> : (
            <table><tbody>
              {ov.recent_records.map((r) => (
                <tr key={r.id}><td className="muted" style={{ whiteSpace: "nowrap" }}>{fmtDate(r.date)}</td><td><b>{r.title}</b><div className="small muted">{RECORD_LABELS[r.type]}{r.professional && ` · ${r.professional}`}</div></td></tr>
              ))}
            </tbody></table>
          )}
        </div>
      </div>

      {ov.metric_stats.length > 0 && (
        <div className="card">
          <div className="spread"><h2>Métricas de los últimos 30 días</h2><a href={`#/p/${p.id}/metricas`} className="small">Ver gráficos</a></div>
          <div className="table-wrap"><table>
            <thead><tr><th>Métrica</th><th className="num">Último</th><th className="num">Prom. 7 d</th><th className="num">Prom. 30 d</th><th className="num">vs. 30 d previos</th><th className="num">Días con dato</th></tr></thead>
            <tbody>
              {ov.metric_stats.map((s) => {
                const t = typeOf(s.metric);
                const dec = t && t.max < 300 ? 1 : 0;
                return (
                  <tr key={s.metric}>
                    <td>{t?.label ?? s.metric}</td>
                    <td className="num">{fmtNum(s.last, dec)} <span className="muted small">{t?.unit}</span></td>
                    <td className="num">{s.avg_7d ? fmtNum(s.avg_7d, dec) : "—"}</td>
                    <td className="num">{s.avg_30d ? fmtNum(s.avg_30d, dec) : "—"}</td>
                    <td className="num">{s.avg_prev_30d ? `${s.trend_pct > 0 ? "▲" : s.trend_pct < 0 ? "▼" : "="} ${fmtNum(Math.abs(s.trend_pct), 1)}%` : "—"}</td>
                    <td className="num">{s.days_30d}</td>
                  </tr>
                );
              })}
            </tbody>
          </table></div>
        </div>
      )}
    </div>
  );
}
