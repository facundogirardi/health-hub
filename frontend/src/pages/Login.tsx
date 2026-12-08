import { useState } from "react";
import { api, ApiError } from "../api";
import type { User } from "../types";
import { Logo } from "../App";

export function Login({ onLogin }: { onLogin: (u: User) => void }) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      onLogin(await api.post<User>("/api/auth/login", { username, password }));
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
        <form onSubmit={submit}>
          <label>Usuario
            <input autoComplete="username" value={username} onChange={(e) => setUsername(e.target.value)} required autoFocus />
          </label>
          <label>Contraseña
            <input type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required />
          </label>
          {error && <div className="error" role="alert">{error}</div>}
          <button className="primary" disabled={busy} style={{ justifyContent: "center" }}>{busy ? "Ingresando…" : "Ingresar"}</button>
          <p className="muted small" style={{ textAlign: "center", margin: 0 }}>Las cuentas las crea el administrador. Sesión cifrada y con vencimiento.</p>
        </form>
      </div>
    </div>
  );
}
