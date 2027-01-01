import { useEffect, useState } from "react";
import { api, ApiError } from "../api";
import type { User } from "../types";
import { Logo } from "../App";

// Solo se guarda el nombre de usuario; la contraseña la guarda el administrador
// de contraseñas del navegador (Chrome, Edge, Safari, Bitwarden...) si el usuario acepta.
const SAVED_USER = "hh:usuario";

export function Login({ onLogin }: { onLogin: (u: User) => void }) {
  const saved = localStorage.getItem(SAVED_USER) ?? "";
  const [username, setUsername] = useState(saved);
  const [password, setPassword] = useState("");
  const [remember, setRemember] = useState(saved !== "");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [demo, setDemo] = useState(false);

  useEffect(() => {
    api.get<{ demo?: boolean }>("/api/meta").then((m) => setDemo(!!m.demo)).catch(() => {});
  }, []);

  const loginDemo = async () => {
    setBusy(true);
    setError("");
    try {
      const u = await api.post<User>("/api/auth/login", { username: "demo", password: "Invitado-2026-Libre!", remember: false });
      onLogin(u);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "No se pudo iniciar la demo");
    } finally {
      setBusy(false);
    }
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const u = await api.post<User>("/api/auth/login", { username, password, remember });
      if (remember) localStorage.setItem(SAVED_USER, username.trim());
      else localStorage.removeItem(SAVED_USER);
      onLogin(u);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "No se pudo conectar");
      setPassword("");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="login-wrap">
      <div className="card login">
        <div className="brand"><Logo /> Health Hub</div>
        <p className="muted small" style={{ textAlign: "center", marginTop: 0 }}>Historia clínica, estudios y métricas de tu familia, en un solo lugar.</p>
        <form onSubmit={submit} method="post" action="/api/auth/login">
          <label>Usuario
            <input id="username" name="username" autoComplete="username" autoCapitalize="none" spellCheck={false} value={username} onChange={(e) => setUsername(e.target.value)} required autoFocus={!saved} />
          </label>
          <label>Contraseña
            <input id="password" name="password" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required autoFocus={!!saved} />
          </label>
          <label className="check">
            <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
            Recordarme en este dispositivo (usuario y sesión por 30 días)
          </label>
          {error && <div className="error" role="alert">{error}</div>}
          <button className="primary" disabled={busy} style={{ justifyContent: "center" }}>{busy ? "Ingresando…" : "Ingresar"}</button>
          {demo && (
            <button type="button" onClick={loginDemo} disabled={busy} style={{ justifyContent: "center" }}>
              Entrar a la demo libre (datos ficticios)
            </button>
          )}
          <p className="muted small" style={{ textAlign: "center", margin: 0 }}>Para guardar también la contraseña, aceptá cuando el navegador lo ofrezca. No marques "Recordarme" en una computadora compartida.</p>
        </form>
      </div>
    </div>
  );
}
