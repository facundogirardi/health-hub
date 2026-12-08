import { useEffect, useMemo, useState } from "react";
import { api, CATEGORY_LABELS, fmtDate, fmtNum, RECORD_LABELS } from "../api";
import { Chart, type Series } from "../components/Chart";
import type { Doc, HealthRecord, MetricDay, Person } from "../types";

// Mediciones que se muestran en la evolución, en este orden. La presión va combinada.
const MEASURES: { key: string; label: string; unit: string; dec: number }[] = [
  { key: "bp", label: "Presión", unit: "mmHg", dec: 0 },
  { key: "weight_kg", label: "Peso", unit: "kg", dec: 1 },
  { key: "height_cm", label: "Altura", unit: "cm", dec: 1 },
  { key: "glucose_mg_dl", label: "Glucemia", unit: "mg/dL", dec: 0 },
  { key: "hr_avg", label: "Pulso", unit: "lpm", dec: 0 },
  { key: "spo2", label: "Saturación", unit: "%", dec: 0 },
  { key: "temperature_c", label: "Temperatura", unit: "°C", dec: 1 },
  { key: "steps", label: "Pasos por día", unit: "", dec: 0 },
  { key: "sleep_hours", label: "Sueño", unit: "h", dec: 1 },
];

// Las que tienen un gráfico de avance arriba de todo.
const PROGRESS = ["weight_kg", "bp", "height_cm", "glucose_mg_dl"];

const MONTHS = ["enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"];
const monthLabel = (ym: string) => `${MONTHS[Number(ym.slice(5, 7)) - 1]} ${ym.slice(0, 4)}`;

type Filter = "todo" | "historia" | "documentos" | "mediciones";

interface Measure { key: string; text: string; delta: string }
interface Month { ym: string; records: HealthRecord[]; docs: Doc[]; measures: Measure[] }

const avg = (xs: number[]) => xs.reduce((a, b) => a + b, 0) / xs.length;

function pointsOf(days: MetricDay[], key: string) {
  return days.filter((d) => d.values[key] !== undefined).map((d) => ({ date: d.date, value: d.values[key] }));
}

function deltaText(cur: number, prev: number | undefined, dec: number, unit: string) {
  if (prev === undefined) return "";
  const d = cur - prev;
  if (Math.abs(d) < Math.pow(10, -dec) / 2) return "= sin cambios";
  return `${d > 0 ? "▲" : "▼"} ${fmtNum(Math.abs(d), dec)}${unit ? " " + unit : ""}`;
}

/** Línea de tiempo por mes: qué pasó (consultas, estudios, documentos) y cómo cambiaron las mediciones. */
export function Evolution({ person }: { person: Person }) {
  const [data, setData] = useState<{ records: HealthRecord[]; docs: Doc[]; days: MetricDay[] } | null>(null);
  const [error, setError] = useState("");
  const [filter, setFilter] = useState<Filter>("todo");

  useEffect(() => {
    const base = `/api/persons/${person.id}`;
    Promise.all([
      api.get<HealthRecord[]>(`${base}/records`),
      api.get<Doc[]>(`${base}/documents`),
      api.get<{ days: MetricDay[] }>(`${base}/metrics?from=all`),
    ])
      .then(([records, docs, m]) => setData({ records, docs, days: [...m.days].sort((a, b) => a.date.localeCompare(b.date)) }))
      .catch((e) => setError(e.message));
  }, [person.id]);

  const months = useMemo<Month[]>(() => {
    if (!data) return [];
    const map = new Map<string, Month>();
    const month = (ym: string) => {
      if (!map.has(ym)) map.set(ym, { ym, records: [], docs: [], measures: [] });
      return map.get(ym)!;
    };
    for (const r of data.records) month(r.date.slice(0, 7)).records.push(r);
    // los documentos adjuntos a un registro ya aparecen con ese registro
    for (const d of data.docs) if (!d.record_id) month((d.date || d.created_at).slice(0, 7)).docs.push(d);

    // promedio mensual de cada medición y cambio respecto del mes anterior con dato
    const byMonth = new Map<string, MetricDay[]>();
    for (const d of data.days) byMonth.set(d.date.slice(0, 7), [...(byMonth.get(d.date.slice(0, 7)) ?? []), d]);
    const prev: Record<string, number> = {};
    const prevDia: Record<string, number> = {};
    for (const ym of [...byMonth.keys()].sort()) {
      const days = byMonth.get(ym)!;
      for (const m of MEASURES) {
        if (m.key === "bp") {
          const sys = days.map((d) => d.values.bp_sys).filter((v) => v !== undefined);
          const dia = days.map((d) => d.values.bp_dia).filter((v) => v !== undefined);
          if (!sys.length || !dia.length) continue;
          const s = avg(sys), di = avg(dia);
          const n = Math.max(sys.length, dia.length);
          const d = prev.bp === undefined ? "" : `máx. ${deltaText(s, prev.bp, 0, "")} · mín. ${deltaText(di, prevDia.bp, 0, "")}`;
          month(ym).measures.push({ key: "bp", text: `${fmtNum(s)}/${fmtNum(di)} mmHg${n > 1 ? ` (promedio de ${n})` : ""}`, delta: d });
          prev.bp = s;
          prevDia.bp = di;
          continue;
        }
        const vals = days.map((d) => d.values[m.key]).filter((v) => v !== undefined);
        if (!vals.length) continue;
        const a = avg(vals);
        month(ym).measures.push({
          key: m.key,
          text: `${fmtNum(a, m.dec)}${m.unit ? " " + m.unit : ""}${vals.length > 1 ? ` (promedio de ${vals.length})` : ""}`,
          delta: deltaText(a, prev[m.key], m.dec, m.unit),
        });
        prev[m.key] = a;
      }
    }
    return [...map.values()].sort((a, b) => b.ym.localeCompare(a.ym));
  }, [data]);

  if (error) return <div className="card empty">{error}</div>;
  if (!data) return <div className="center"><div className="spinner" /></div>;

  const progress = PROGRESS.map((k) => {
    const m = MEASURES.find((x) => x.key === k)!;
    const series: Series[] = k === "bp"
      ? [{ key: "bp_sys", label: "Máxima", color: "var(--series-1)", points: pointsOf(data.days, "bp_sys") }, { key: "bp_dia", label: "Mínima", color: "var(--series-2)", points: pointsOf(data.days, "bp_dia") }]
      : [{ key: k, label: m.label, color: "var(--series-1)", points: pointsOf(data.days, k) }];
    return { m, series };
  }).filter((p) => p.series[0].points.length > 0);

  const visible = months
    .map((mo) => ({
      ...mo,
      records: filter === "todo" || filter === "historia" ? mo.records : [],
      docs: filter === "todo" || filter === "documentos" ? mo.docs : [],
      measures: filter === "todo" || filter === "mediciones" ? mo.measures : [],
    }))
    .filter((mo) => mo.records.length + mo.docs.length + mo.measures.length > 0);

  return (
    <div className="stack">
      {progress.length > 0 && (
        <div className="grid2">
          {progress.map(({ m, series }) => {
            const pts = series[0].points;
            const first = pts[0], last = pts[pts.length - 1];
            const fmtV = (p: { date: string; value: number }) =>
              m.key === "bp" ? `${fmtNum(p.value)}/${fmtNum(series[1].points.find((x) => x.date === p.date)?.value ?? NaN)}` : fmtNum(p.value, m.dec);
            return (
              <div className="card" key={m.key}>
                <div className="spread">
                  <h2 style={{ margin: 0 }}>{m.label}</h2>
                  <span className="muted small">{pts.length} {pts.length === 1 ? "medición" : "mediciones"}</span>
                </div>
                <p className="small" style={{ margin: "4px 0 8px" }}>
                  {pts.length === 1 ? (
                    <>Única medición: <b>{fmtV(last)} {m.unit}</b> el {fmtDate(last.date)}</>
                  ) : (
                    <>
                      {fmtDate(first.date)}: <b>{fmtV(first)}</b> → {fmtDate(last.date)}: <b>{fmtV(last)} {m.unit}</b>
                      {m.key !== "bp" && <span className="muted"> · {deltaText(last.value, first.value, m.dec, m.unit)}</span>}
                    </>
                  )}
                </p>
                {pts.length > 1 && <Chart series={series} kind="line" unit={m.unit} decimals={m.dec} height={150} ariaLabel={`Evolución de ${m.label.toLowerCase()} de ${person.name}`} />}
              </div>
            );
          })}
        </div>
      )}

      <div className="spread">
        <div className="chips" role="group" aria-label="Filtrar la línea de tiempo">
          {([["todo", "Todo"], ["historia", "Consultas y estudios"], ["documentos", "Documentos"], ["mediciones", "Mediciones"]] as [Filter, string][]).map(([k, label]) => (
            <button key={k} className={"chip" + (filter === k ? " on" : "")} aria-pressed={filter === k} onClick={() => setFilter(k)}>{label}</button>
          ))}
        </div>
        <span className="muted small">Las mediciones se muestran como promedio del mes, con el cambio respecto del mes anterior con datos.</span>
      </div>

      {visible.length === 0 ? (
        <div className="card empty">Todavía no hay nada para mostrar. Cargá un control, un registro o un estudio y vas a ver acá cómo evoluciona.</div>
      ) : (
        <ol className="evo">
          {visible.map((mo) => (
            <li key={mo.ym}>
              <h3>{monthLabel(mo.ym)}</h3>
              <div className="card stack">
                {[...mo.records].sort((a, b) => b.date.localeCompare(a.date)).map((r) => (
                  <div key={r.id} className="evo-item">
                    <span className="evo-date">{fmtDate(r.date)}</span>
                    <div>
                      <span className="chip">{RECORD_LABELS[r.type] ?? r.type}</span> <b>{r.title}</b>
                      <div className="small muted">
                        {[r.professional, r.specialty, r.institution].filter(Boolean).join(" · ")}
                        {(r.document_ids?.length ?? 0) > 0 && ` · 📎 ${r.document_ids!.length} adjunto${r.document_ids!.length > 1 ? "s" : ""}`}
                      </div>
                      {r.diagnosis && <div className="small">Diagnóstico: {r.diagnosis}</div>}
                    </div>
                  </div>
                ))}
                {mo.docs.map((d) => (
                  <div key={d.id} className="evo-item">
                    <span className="evo-date">{fmtDate(d.date || d.created_at)}</span>
                    <div>📄 <b>{d.description || d.filename}</b> <span className="small muted">· {CATEGORY_LABELS[d.category] ?? d.category}</span></div>
                  </div>
                ))}
                {mo.measures.length > 0 && (
                  <table className="evo-measures">
                    <tbody>
                      {mo.measures.map((m) => (
                        <tr key={m.key}>
                          <td>{MEASURES.find((x) => x.key === m.key)?.label}</td>
                          <td className="num">{m.text}</td>
                          <td className="num muted small">{m.delta}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}
