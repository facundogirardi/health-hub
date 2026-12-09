import { useEffect, useRef, useState } from "react";

// Campo de fecha que siempre muestra DD/MM/AAAA, sin depender del idioma del navegador
// (el <input type="date"> nativo usa el formato del sistema). El valor es ISO (AAAA-MM-DD).

const toText = (iso: string) => (iso ? `${iso.slice(8, 10)}/${iso.slice(5, 7)}/${iso.slice(0, 4)}` : "");

export function parseDMY(t: string): string | null {
  const m = /^(\d{1,2})\/(\d{1,2})\/(\d{4})$/.exec(t.trim());
  if (!m) return null;
  const iso = `${m[3]}-${m[2].padStart(2, "0")}-${m[1].padStart(2, "0")}`;
  const d = new Date(iso + "T12:00:00Z");
  return !Number.isNaN(d.getTime()) && d.toISOString().slice(0, 10) === iso ? iso : null;
}

export function DateInput({ value, onChange, min, max, required, autoFocus }: {
  value: string; onChange: (iso: string) => void; min?: string; max?: string; required?: boolean; autoFocus?: boolean;
}) {
  const [text, setText] = useState(toText(value));
  const input = useRef<HTMLInputElement>(null);
  const picker = useRef<HTMLInputElement>(null);

  // Si el valor cambia desde afuera (por ejemplo, al mover la otra fecha), se actualiza el texto.
  useEffect(() => {
    if (parseDMY(text) !== value && !(value === "" && text.trim() === "")) setText(toText(value));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [value]);

  const iso = parseDMY(text);
  const error = text.trim() === ""
    ? (required ? "Completá la fecha (DD/MM/AAAA)" : "")
    : !iso ? "Fecha inválida: usá DD/MM/AAAA"
    : min && iso < min ? `No puede ser anterior al ${toText(min)}`
    : max && iso > max ? `No puede ser posterior al ${toText(max)}`
    : "";
  useEffect(() => input.current?.setCustomValidity(error), [error]);

  const type = (t: string) => {
    let v = t.replace(/[^\d/]/g, "").slice(0, 10);
    // Agrega la barra sola al escribir el día y el mes con dos dígitos.
    if (v.length > text.length && (/^\d{2}$/.test(v) || /^\d{1,2}\/\d{2}$/.test(v))) v += "/";
    setText(v);
    if (v.trim() === "") onChange("");
    else {
      const p = parseDMY(v);
      if (p) onChange(p);
    }
  };

  return (
    <span className="date-input">
      <input ref={input} value={text} onChange={(e) => type(e.target.value)} placeholder="DD/MM/AAAA" inputMode="numeric" required={required} autoFocus={autoFocus} />
      <button type="button" className="ghost" aria-label="Elegir en el calendario" onClick={() => {
        const p = picker.current;
        if (!p) return;
        try { p.showPicker(); } catch { p.click(); }
      }}>📅</button>
      <input ref={picker} type="date" tabIndex={-1} aria-hidden="true" className="date-native" value={iso ?? ""} min={min} max={max}
        onChange={(e) => { setText(toText(e.target.value)); onChange(e.target.value); }} />
    </span>
  );
}
