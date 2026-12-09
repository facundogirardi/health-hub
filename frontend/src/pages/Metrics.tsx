import { useCallback, useEffect, useMemo, useState } from "react";
import { api, ApiError, daysAgo, fmtDate, fmtNum, today } from "../api";
import { useApp } from "../App";
import { Chart, type Series } from "../components/Chart";
import { Modal } from "../components/Modal";
import type { ImportResult, MetricDay, MetricType, Person, Stat } from "../types";
import { DateInput } from "../components/DateInput";

const RANGES: [string, string][] = [["30", "30 días"], ["90", "90 días"], ["365", "1 año"], ["all", "Todo"]];

// Con rangos largos se agrupa por semana (promedio diario de la semana) para que se lea.
function bucket(days: MetricDay[], weekly: boolean): MetricDay[] {
  if (!weekly) return days;
  const groups = new Map<string, Record<string, number[]>>();
  for (const d of days) {
    const t = new Date(d.date + "T00:00:00Z");
    t.setUTCDate(t.getUTCDate() - ((t.getUTCDay() + 6) % 7)); // lunes
    const k = t.toISOString().slice(0, 10);
    const g = groups.get(k) ?? {};
    for (const [m, v] of Object.entries(d.values)) (g[m] ??= []).push(v);
    groups.set(k, g);
  }
  return [...groups.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([date, g]) => ({
    person_id: "", date, sources: {},
    values: Object.fromEntries(Object.entries(g).map(([m, vs]) => [m, vs.reduce((a, b) => a + b, 0) / vs.length])),
  }));
}

const decimalsFor = (t: MetricType) => (t.max <= 50 || t.key === "weight_kg" || t.key === "distance_km" || t.key === "temperature_c" ? 1 : 0);

export function Metrics({ person }: { person: Person }) {
  const { meta } = useApp();
  const [range, setRange] = useState("90");
  const [data, setData] = useState<{ days: MetricDay[]; stats: Stat[] } | null>(null);
  const [table, setTable] = useState(false);
  const [importing, setImporting] = useState(false);
  const [adding, setAdding] = useState(false);

  const from = range === "all" ? "all" : daysAgo(Number(range));
  const load = useCallback(() => {
    api.get<{ days: MetricDay[]; stats: Stat[] }>(`/api/persons/${person.id}/metrics?from=${from}&to=${today()}`).then(setData);
  }, [person.id, from]);
  useEffect(load, [load]);

  const weekly = range === "365" || range === "all";
  const days = useMemo(() => bucket(data?.days ?? [], weekly), [data, weekly]);
  const present = useMemo(() => new Set((data?.days ?? []).flatMap((d) => Object.keys(d.values))), [data]);
  const types = meta.metric_types.filter((t) => present.has(t.key) && t.key !== "bp_dia");

  const seriesFor = (key: string, label: string, color: string): Series => ({
    key, label, color, points: days.filter((d) => d.values[key] !== undefined).map((d) => ({ date: d.date, value: d.values[key] })),
  });

  return (
    <div className="stack">
      <div className="spread">
        <div className="seg" role="group" aria-label="Período">
          {RANGES.map(([k, l]) => <button key={k} className={range === k ? "active" : ""} onClick={() => setRange(k)}>{l}</button>)}
        </div>
        <div className="row">
          <button onClick={() => setTable((t) => !t)}>{table ? "📈 Ver gráficos" : "▦ Ver tabla"}</button>
          <button onClick={() => setAdding(true)}>＋ Cargar a mano</button>
          <button className="primary" onClick={() => setImporting(true)}>⬆ Importar Google Fit</button>
          <a className="btn" href={`/api/persons/${person.id}/metrics/export?format=csv&from=${from}&to=${today()}`}>⬇ CSV</a>
          <a className="btn" href={`/api/persons/${person.id}/metrics/export?format=json&from=${from}&to=${today()}`}>⬇ JSON</a>
        </div>
      </div>

      {!data ? <div className="center"><div className="spinner" /></div> : data.days.length === 0 ? (
        <div className="card empty">
          <h2>Sin métricas en este período</h2>
          <p>Importá tus datos de Google Fit (pasos, distancia, calorías, frecuencia cardíaca, peso) o cargá presión, glucemia y otros valores a mano.</p>
          <button className="primary" onClick={() => setImporting(true)}>⬆ Importar Google Fit</button>
        </div>
      ) : table ? (
        <MetricTable days={data.days} personId={person.id} onChange={load} />
      ) : (
        <>
          {weekly && <p className="muted small" style={{ margin: 0 }}>Período largo: cada punto es el promedio diario de una semana.</p>}
          <div className="grid2">
            {types.map((t) => {
              const st = data.stats.find((s) => s.metric === t.key);
              const dec = decimalsFor(t);
              const isBP = t.key === "bp_sys";
              const series = isBP
                ? [seriesFor("bp_sys", "Sistólica", "var(--series-1)"), seriesFor("bp_dia", "Diastólica", "var(--series-2)")]
                : [seriesFor(t.key, t.label, "var(--series-1)")];
              return (
                <div className="card metric-card" key={t.key}>
                  <div className="head">
                    <h3>{isBP ? "Presión arterial" : t.label}</h3>
                    {st && <span className="muted small">último {fmtDate(st.last_date)}</span>}
                  </div>
                  {st && (
                    <div className="row" style={{ marginBottom: 8 }}>
                      <span className="big">{fmtNum(st.last, dec)}{isBP && data.stats.find((s) => s.metric === "bp_dia") ? `/${fmtNum(data.stats.find((s) => s.metric === "bp_dia")!.last)}` : ""}</span>
                      <span className="muted small">{t.unit}</span>
                      {st.avg_30d > 0 && <span className="muted small">· prom. 30 d {fmtNum(st.avg_30d, dec)}</span>}
                    </div>
                  )}
                  <Chart series={series} kind={t.agg === "sum" ? "bar" : "line"} unit={t.unit} decimals={dec} ariaLabel={`${t.label} de ${person.name}`} />
                </div>
              );
            })}
          </div>
        </>
      )}
      {importing && <ImportDialog personId={person.id} onClose={() => setImporting(false)} onDone={() => { setImporting(false); load(); }} />}
      {adding && <ManualEntry personId={person.id} onClose={() => setAdding(false)} onDone={() => { setAdding(false); load(); }} />}
    </div>
  );
}

function MetricTable({ days, personId, onChange }: { days: MetricDay[]; personId: string; onChange: () => void }) {
  const { meta } = useApp();
  const keys = meta.metric_types.filter((t) => days.some((d) => d.values[t.key] !== undefined));
  const del = async (date: string, metric: string) => {
    if (!confirm(`¿Borrar ${metric} del ${fmtDate(date)}?`)) return;
    await api.del(`/api/persons/${personId}/metrics/${date}/${metric}`);
    onChange();
  };
  return (
    <div className="card table-wrap" style={{ padding: 0, maxHeight: 600, overflowY: "auto" }}>
      <table>
        <thead style={{ position: "sticky", top: 0, background: "var(--surface-1)" }}>
          <tr><th>Fecha</th>{keys.map((t) => <th key={t.key} className="num">{t.label}<div className="small muted">{t.unit}</div></th>)}</tr>
        </thead>
        <tbody>
          {[...days].reverse().map((d) => (
            <tr key={d.date}>
              <td style={{ whiteSpace: "nowrap" }}>{fmtDate(d.date)}</td>
              {keys.map((t) => (
                <td key={t.key} className="num" title={d.sources[t.key] ? `Origen: ${d.sources[t.key]}` : ""}>
                  {d.values[t.key] !== undefined ? (
                    <span>{fmtNum(d.values[t.key], decimalsFor(t))} {d.sources[t.key] === "manual" && <button className="ghost danger small" style={{ padding: "0 4px" }} onClick={() => del(d.date, t.key)} aria-label="Borrar">✕</button>}</span>
                  ) : <span className="muted">·</span>}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function ImportDialog({ personId, onClose, onDone }: { personId: string; onClose: () => void; onDone: () => void }) {
  const { meta, toast } = useApp();
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<ImportResult | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const send = async (dry: boolean) => {
    if (!file) return;
    setBusy(true);
    setError("");
    const fd = new FormData();
    fd.append("file", file);
    fd.append("dry_run", String(dry));
    try {
      const r = await api.post<ImportResult>(`/api/persons/${personId}/metrics/import`, fd);
      if (dry) setPreview(r);
      else {
        toast(`Importados ${r.values} valores de ${r.days} días`);
        onDone();
      }
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Error");
      setPreview(null);
    } finally {
      setBusy(false);
    }
  };

  const label = (k: string) => meta.metric_types.find((t) => t.key === k)?.label ?? k;

  return (
    <Modal title="Importar métricas de Google Fit" onClose={onClose}>
      <div className="stack">
        <div className="notice small">
          <b>Cómo exportar tus datos:</b>
          <ol style={{ margin: "6px 0 0", paddingLeft: 18 }}>
            <li>Entrá a <a href="https://takeout.google.com" target="_blank" rel="noreferrer noopener">takeout.google.com</a>, tocá <i>Anular selección</i> y marcá solo <b>Fit</b>.</li>
            <li>Descargá el ZIP. Si pesa menos de 30 MB subilo entero; si no, abrilo y subí el archivo <code>Fit/Daily activity metrics/Daily activity metrics.csv</code> (o <i>Métricas de actividad diarias.csv</i>).</li>
          </ol>
          <div style={{ marginTop: 6 }}>También acepta un CSV propio con columnas <code>fecha</code> y una por métrica (pasos, peso…), o <code>fecha,tipo,valor</code>. La API web de Google Fit fue discontinuada por Google; Takeout es la vía oficial y gratuita.</div>
        </div>
        <input type="file" accept=".zip,.csv,text/csv,application/zip" onChange={(e) => { setFile(e.target.files?.[0] ?? null); setPreview(null); setError(""); }} />
        {error && <div className="error" role="alert">{error}</div>}
        {preview && (
          <div className="card">
            <h3>Vista previa</h3>
            <p className="small">{preview.days} días entre {fmtDate(preview.from)} y {fmtDate(preview.to)} · {preview.values} valores{preview.skipped ? ` · ${preview.skipped} descartados (vacíos o fuera de rango)` : ""}</p>
            <div className="chips">{Object.entries(preview.by_metric).map(([k, n]) => <span key={k} className="chip">{label(k)}: {n}</span>)}</div>
            {preview.warnings?.map((w) => <div key={w} className="small muted">{w}</div>)}
            <p className="small muted">Si ya había datos de esos días, se actualizan solo las métricas que vienen en el archivo.</p>
          </div>
        )}
        <div className="row">
          {!preview
            ? <button className="primary" disabled={!file || busy} onClick={() => send(true)}>{busy ? "Analizando…" : "Analizar archivo"}</button>
            : <button className="primary" disabled={busy} onClick={() => send(false)}>{busy ? "Importando…" : `Importar ${preview.values} valores`}</button>}
          <button onClick={onClose}>Cancelar</button>
        </div>
      </div>
    </Modal>
  );
}

function ManualEntry({ personId, onClose, onDone }: { personId: string; onClose: () => void; onDone: () => void }) {
  const { meta, toast } = useApp();
  const [date, setDate] = useState(today());
  const [vals, setVals] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const featured = ["bp_sys", "bp_dia", "weight_kg", "glucose_mg_dl", "hr_avg", "spo2", "temperature_c", "sleep_hours", "steps"];
  const rank = (k: string) => (featured.includes(k) ? featured.indexOf(k) : 99);
  const types = [...meta.metric_types].sort((a, b) => rank(a.key) - rank(b.key));

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    const values = Object.fromEntries(Object.entries(vals).filter(([, v]) => v.trim() !== "").map(([k, v]) => [k, Number(v.replace(",", "."))]));
    if (!Object.keys(values).length) return setError("Cargá al menos un valor");
    try {
      await api.post(`/api/persons/${personId}/metrics`, { date, values });
      toast("Valores guardados");
      onDone();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Error");
    }
  };

  return (
    <Modal title="Cargar valores a mano" onClose={onClose}>
      <form onSubmit={save} className="stack">
        <label style={{ maxWidth: 220 }}>Fecha<DateInput value={date} max={today()} onChange={setDate} required /></label>
        <div className="form">
          {types.map((t) => (
            <label key={t.key}>{t.label} ({t.unit})
              <input inputMode="decimal" value={vals[t.key] ?? ""} onChange={(e) => setVals({ ...vals, [t.key]: e.target.value })} placeholder={`${t.min}–${t.max}`} />
            </label>
          ))}
        </div>
        {error && <div className="error" role="alert">{error}</div>}
        <div className="row"><button className="primary">Guardar</button><button type="button" onClick={onClose}>Cancelar</button></div>
      </form>
    </Modal>
  );
}
