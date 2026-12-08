import { useEffect, useMemo, useRef, useState } from "react";
import { fmtDate, fmtNum } from "../api";

export interface Series {
  key: string;
  label: string;
  color: string; // variable CSS de la serie, ej. "var(--series-1)"
  points: { date: string; value: number }[];
}

interface Props {
  series: Series[];
  kind: "bar" | "line";
  unit: string;
  decimals?: number;
  height?: number;
  ariaLabel: string;
}

const M = { top: 12, right: 12, bottom: 26, left: 48 };

// "Lindos" valores de eje: 1, 2, 2.5, 5 × 10^n.
function niceTicks(min: number, max: number, count = 4): number[] {
  if (min === max) {
    min = min === 0 ? 0 : min * 0.9;
    max = max === 0 ? 1 : max * 1.1;
  }
  const raw = (max - min) / count;
  const pow = Math.pow(10, Math.floor(Math.log10(raw)));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * pow).find((s) => s >= raw) ?? raw;
  const start = Math.floor(min / step) * step;
  const out: number[] = [];
  for (let v = start; v <= max + step * 0.5; v += step) out.push(Number(v.toFixed(10)));
  return out;
}

const dayMs = 86400000;
const toT = (d: string) => Date.parse(d + "T00:00:00Z");

export function Chart({ series, kind, unit, decimals = 0, height = 180, ariaLabel }: Props) {
  const wrap = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(600);
  const [hover, setHover] = useState<number | null>(null);

  useEffect(() => {
    const el = wrap.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => setWidth(Math.max(260, e.contentRect.width)));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const model = useMemo(() => {
    const dates = Array.from(new Set(series.flatMap((s) => s.points.map((p) => p.date)))).sort();
    if (dates.length === 0) return null;
    const values = series.flatMap((s) => s.points.map((p) => p.value));
    let lo = Math.min(...values);
    const hi = Math.max(...values);
    if (kind === "bar") lo = 0; // las barras siempre nacen en cero
    else lo = lo - (hi - lo) * 0.15;
    const ticks = niceTicks(lo, hi);
    const yMin = kind === "bar" ? 0 : ticks[0];
    const yMax = ticks[ticks.length - 1];
    const t0 = toT(dates[0]);
    const t1 = toT(dates[dates.length - 1]);
    const span = Math.max(1, (t1 - t0) / dayMs + 1);
    return { dates, ticks, yMin, yMax, t0, span };
  }, [series, kind]);

  if (!model) return <div className="chart-empty">Sin datos en este período</div>;

  const iw = width - M.left - M.right;
  const ih = height - M.top - M.bottom;
  const slot = iw / model.span;
  const x = (d: string) => M.left + ((toT(d) - model.t0) / dayMs + 0.5) * slot;
  const y = (v: number) => M.top + ih - ((v - model.yMin) / (model.yMax - model.yMin || 1)) * ih;
  const barW = Math.max(1, Math.min(24, slot - 2)); // tope de 24px y 2px de aire entre barras
  const r = Math.min(4, barW / 2);

  // Etiquetas del eje X: ~5 fechas repartidas.
  const xLabels = model.dates.filter((_, i, a) => a.length <= 5 || i % Math.ceil(a.length / 5) === 0);

  const onMove = (e: React.PointerEvent<SVGSVGElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const px = ((e.clientX - rect.left) / rect.width) * width;
    let best = 0;
    let bestD = Infinity;
    model.dates.forEach((d, i) => {
      const dist = Math.abs(x(d) - px);
      if (dist < bestD) [best, bestD] = [i, dist];
    });
    setHover(best);
  };

  const hd = hover !== null ? model.dates[hover] : null;
  const hx = hd ? x(hd) : 0;

  return (
    <div className="chart" ref={wrap}>
      {series.length >= 2 && (
        <div className="legend">
          {series.map((s) => (
            <span key={s.key}><i style={{ background: s.color }} />{s.label}</span>
          ))}
        </div>
      )}
      <svg
        width={width}
        height={height}
        role="img"
        aria-label={ariaLabel}
        onPointerMove={onMove}
        onPointerLeave={() => setHover(null)}
        style={{ touchAction: "pan-y" }}
      >
        {model.ticks.map((t) => (
          <g key={t}>
            <line x1={M.left} x2={width - M.right} y1={y(t)} y2={y(t)} className="grid" />
            <text x={M.left - 8} y={y(t)} className="axis" textAnchor="end" dominantBaseline="middle">
              {fmtNum(t, t % 1 ? 1 : 0)}
            </text>
          </g>
        ))}
        {xLabels.map((d) => (
          <text key={d} x={x(d)} y={height - 6} className="axis" textAnchor="middle">
            {fmtDate(d).slice(0, 5)}
          </text>
        ))}
        {hd && <line x1={hx} x2={hx} y1={M.top} y2={M.top + ih} className="crosshair" />}

        {kind === "bar" &&
          series.map((s) =>
            s.points.map((p) => {
              const top = y(p.value);
              const h = Math.max(0, M.top + ih - top);
              const bx = x(p.date) - barW / 2;
              // 4px redondeado en el extremo de datos, recto en la base.
              const d = h <= r
                ? `M${bx},${M.top + ih} v${-h} h${barW} v${h} z`
                : `M${bx},${M.top + ih} V${top + r} Q${bx},${top} ${bx + r},${top} H${bx + barW - r} Q${bx + barW},${top} ${bx + barW},${top + r} V${M.top + ih} z`;
              return <path key={s.key + p.date} d={d} fill={s.color} opacity={hd && hd !== p.date ? 0.55 : 1} />;
            }),
          )}

        {kind === "line" &&
          series.map((s) => {
            const pts = s.points;
            const path = pts.map((p, i) => `${i ? "L" : "M"}${x(p.date)},${y(p.value)}`).join(" ");
            const last = pts[pts.length - 1];
            return (
              <g key={s.key}>
                <path d={path} fill="none" stroke={s.color} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
                {pts.length <= 40 &&
                  pts.map((p) => <circle key={p.date} cx={x(p.date)} cy={y(p.value)} r={3} fill={s.color} className="ring" />)}
                {last && <circle cx={x(last.date)} cy={y(last.value)} r={4} fill={s.color} className="ring" />}
              </g>
            );
          })}

        {kind === "line" && hd &&
          series.map((s) => {
            const p = s.points.find((q) => q.date === hd);
            return p ? <circle key={s.key} cx={hx} cy={y(p.value)} r={5} fill={s.color} className="ring" /> : null;
          })}
      </svg>
      {hd && (
        <div
          className="tooltip"
          style={{ left: Math.min(Math.max(hx, 70), width - 70), top: 4 }}
          role="status"
        >
          <b>{fmtDate(hd)}</b>
          {series.map((s) => {
            const p = s.points.find((q) => q.date === hd);
            return p ? (
              <div key={s.key}>
                {series.length > 1 && <i style={{ background: s.color }} />}
                {series.length > 1 ? s.label + ": " : ""}
                <span className="tv">{fmtNum(p.value, decimals)}</span> {unit}
              </div>
            ) : null;
          })}
        </div>
      )}
    </div>
  );
}
