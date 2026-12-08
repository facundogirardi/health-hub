import { useState } from "react";
import { api, ApiError } from "../api";
import type { User } from "../types";

export function ChangePassword({ user, onDone, forced }: { user: User; onDone: (u: User) => void; forced?: boolean }) {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [repeat, setRepeat] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (next !== repeat) return setError("Las contraseñas nuevas no coinciden");
    setBusy(true);
    setError("");
    try {
      onDone(await api.post<User>("/api/auth/password", { current, new: next }));
      setCurrent(""); setNext(""); setRepeat("");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="stack">
      <div>
        <h2>{forced ? "Elegí tu contraseña" : "Cambiar contraseña"}</h2>
        <p className="muted small">
          {forced ? `Hola ${user.display_name}: tu cuenta tiene una contraseña temporal. ` : ""}
          Al menos 10 caracteres, con letras y números. Se cierran las sesiones en otros dispositivos.
        </p>
      </div>
      <label>Contraseña actual<input type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} required /></label>
      <label>Contraseña nueva<input type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} required minLength={10} /></label>
      <label>Repetir contraseña nueva<input type="password" autoComplete="new-password" value={repeat} onChange={(e) => setRepeat(e.target.value)} required /></label>
      {error && <div className="error" role="alert">{error}</div>}
      <button className="primary" disabled={busy}>{busy ? "Guardando…" : "Guardar"}</button>
    </form>
  );
}
