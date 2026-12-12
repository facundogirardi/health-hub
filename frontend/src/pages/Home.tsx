import { useEffect, useState } from "react";
import { api } from "../api";
import { personColor, useApp } from "../App";
import type { Prescription } from "../types";
import { TodayDoses } from "../components/TodayDoses";
import { isOTC, remindText, rxName, stockText } from "./Prescriptions";

type Rx = Prescription & { person_name: string };

export function Home() {
  const { user, persons } = useApp();
  const admin = user.role === "admin";
  const [due, setDue] = useState<Rx[]>([]);
  useEffect(() => {
    api.get<Rx[]>("/api/prescriptions").then((xs) => setDue(xs.filter((x) => x.remind_due || x.stock_due))).catch(() => {});
  }, [persons.length]);
  return (
    <div className="stack">
      <div>
        <h1>Hola, {user.display_name}</h1>
        <p className="muted">{admin ? "Elegí una persona para ver su historia clínica, estudios y métricas, o agregá a alguien de tu familia." : "Elegí una ficha para ver su historia clínica, estudios y métricas."}</p>
      </div>
      <TodayDoses />
      {due.filter((x) => x.remind_due).map((x) => (
        <a key={x.id} href={`#/p/${x.person_id}/recetas`} className="notice" style={{ borderColor: "var(--warn)", color: "inherit", textDecoration: "none" }}>
          <b style={{ color: "var(--warn)" }}>🔔 {x.person_name} · {rxName(x)}:</b> {remindText(x)}
        </a>
      ))}
      {due.filter((x) => x.stock_due).map((x) => (
        <a key={"s" + x.id} href={`#/p/${x.person_id}/pastillas`} className="notice" style={{ borderColor: "var(--danger)", color: "inherit", textDecoration: "none" }}>
          <b style={{ color: "var(--danger)" }}>{isOTC(x) ? "🛒" : "💊"} {x.person_name} · {rxName(x)}:</b> {stockText(x)}
        </a>
      ))}
      {persons.length === 0 ? (
        <div className="card empty">
          {admin ? (
            <>
              <h2>Todavía no cargaste a nadie</h2>
              <p>Empezá por vos: datos básicos, alergias, medicación y contactos de emergencia. Después vas a poder subir estudios en PDF e importar tus métricas de Google Fit.</p>
              <a className="btn primary" href="#/nueva-persona">＋ Agregar persona</a>
            </>
          ) : (
            <>
              <h2>Todavía no tenés una ficha</h2>
              <p>Pedile al administrador que te comparta tu ficha. Cuando lo haga, vas a entrar directo a ella.</p>
            </>
          )}
        </div>
      ) : (
        <div className="grid2">
          {persons.map((p, i) => (
            <a key={p.id} href={`#/p/${p.id}`} className="card" style={{ textDecoration: "none", color: "inherit" }}>
              <div className="row">
                <span className="avatar" style={{ background: personColor(p, i), width: 44, height: 44, fontSize: 18 }}>{p.name.slice(0, 1).toUpperCase()}</span>
                <div>
                  <h2 style={{ margin: 0 }}>{p.name}</h2>
                  <div className="muted small">{[p.relation, p.blood_type && `Grupo ${p.blood_type}`, p.insurance].filter(Boolean).join(" · ")}</div>
                </div>
              </div>
              {(p.allergies?.length ?? 0) > 0 && (
                <div className="chips" style={{ marginTop: 12 }}>
                  {p.allergies!.map((a) => <span key={a} className="chip alert">⚠ {a}</span>)}
                </div>
              )}
              {p.members.length > 1 && <div className="muted small" style={{ marginTop: 10 }}>Compartida con {p.members.length - 1} {p.members.length === 2 ? "persona" : "personas"}</div>}
            </a>
          ))}
        </div>
      )}
      <div className="notice small">
        🔒 Tus datos de salud se guardan cifrados en Google Cloud y solo los ven los usuarios con quienes compartas cada ficha. Ni el administrador puede ver fichas que no le compartiste.
      </div>
    </div>
  );
}
