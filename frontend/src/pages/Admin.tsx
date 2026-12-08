import { useCallback, useEffect, useState } from "react";
import { api, ApiError, fmtBytes, fmtNum } from "../api";
import { useApp } from "../App";
import { Modal } from "../components/Modal";
import type { AdminOverview, User } from "../types";

export function Admin({ tab }: { tab: string }) {
  const { go } = useApp();
  return (
    <div>
      <h1>Administración</h1>
      <nav className="tabs">
        <button className={tab === "estado" ? "active" : ""} onClick={() => go("/admin/estado")}>Estado y métricas</button>
        <button className={tab === "usuarios" ? "active" : ""} onClick={() => go("/admin/usuarios")}>Usuarios</button>
        <button className={tab === "auditoria" ? "active" : ""} onClick={() => go("/admin/auditoria")}>Auditoría</button>
      </nav>
      {tab === "usuarios" ? <Users /> : <Status audit={tab === "auditoria"} />}
    </div>
  );
}

function Status({ audit }: { audit: boolean }) {
  const [o, setO] = useState<AdminOverview | null>(null);
  useEffect(() => {
    const load = () => api.get<AdminOverview>("/api/admin/overview").then(setO);
    load();
    const t = setInterval(load, 10000);
    return () => clearInterval(t);
  }, []);
  if (!o) return <div className="center"><div className="spinner" /></div>;
  const a = o.app;
  const pct = o.storage_limit_bytes ? (o.document_bytes * 100) / o.storage_limit_bytes : 0;

  if (audit) {
    return (
      <div className="card table-wrap" style={{ padding: 0 }}>
        <table>
          <thead><tr><th>Fecha</th><th>Usuario</th><th>Acción</th><th>Objeto</th><th>IP</th></tr></thead>
          <tbody>
            {o.audit.map((e) => (
              <tr key={e.id}>
                <td style={{ whiteSpace: "nowrap" }}>{new Date(e.time).toLocaleString("es-AR")}</td>
                <td>{e.username || "—"}</td>
                <td><span className={"chip" + (e.action.includes("fallido") ? " alert" : "")}>{e.action}</span></td>
                <td className="small muted">{e.target}</td>
                <td className="small muted">{e.ip}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  }

  return (
    <div className="stack">
      <div className="tiles">
        <div className="tile"><div className="k">Pedidos desde el inicio</div><div className="v">{fmtNum(a.requests)}</div><div className="d">instancia activa hace {a.uptime}</div></div>
        <div className="tile"><div className="k">Errores 5xx</div><div className="v">{fmtNum(a.errors)}</div><div className="d">{a.requests ? fmtNum((a.errors * 100) / a.requests, 2) : 0}% de los pedidos</div></div>
        <div className="tile"><div className="k">Latencia p50 / p95</div><div className="v">{fmtNum(a.p50_ms, 0)} / {fmtNum(a.p95_ms, 0)} ms</div><div className="d">p99 {fmtNum(a.p99_ms, 0)} ms</div></div>
        <div className="tile"><div className="k">Usuarios</div><div className="v">{o.users}</div><div className="d">{o.active_users_30d} activos en 30 días</div></div>
        <div className="tile"><div className="k">Logins ok / fallidos</div><div className="v">{a.events.login_ok ?? 0} / {a.events.login_fail ?? 0}</div><div className="d">{a.events.login_blocked ?? 0} bloqueos por fuerza bruta</div></div>
      </div>
      <div className="card">
        <div className="spread"><h2>Almacenamiento de documentos</h2><span className="muted small">{o.documents} archivos</span></div>
        <div className="bar-meter" role="meter" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} aria-label="Espacio usado"><i style={{ width: `${Math.min(100, pct)}%` }} /></div>
        <div className="small muted" style={{ marginTop: 6 }}>{fmtBytes(o.document_bytes)} de {fmtBytes(o.storage_limit_bytes)} ({fmtNum(pct, 1)}%) · el límite mantiene el uso dentro de la capa gratuita de Cloud Storage</div>
      </div>
      <div className="card table-wrap">
        <h2>Pedidos por ruta</h2>
        <table>
          <thead><tr><th>Ruta</th><th className="num">Pedidos</th><th className="num">4xx</th><th className="num">5xx</th><th className="num">Prom. ms</th></tr></thead>
          <tbody>{a.routes.slice(0, 25).map((r) => (
            <tr key={r.route}><td><code className="small">{r.route}</code></td><td className="num">{fmtNum(r.count)}</td><td className="num">{r.client_errors}</td><td className="num">{r.errors}</td><td className="num">{fmtNum(r.avg_ms, 1)}</td></tr>
          ))}</tbody>
        </table>
        <p className="small muted">Las métricas de la instancia también están en <a href="/metrics" target="_blank">/metrics</a> (formato Prometheus). Versión {o.version}.</p>
      </div>
    </div>
  );
}

function Users() {
  const { user: me, toast } = useApp();
  const [users, setUsers] = useState<User[]>([]);
  const [creating, setCreating] = useState(false);
  const [resetting, setResetting] = useState<User | null>(null);
  const load = useCallback(() => { api.get<User[]>("/api/users").then(setUsers); }, []);
  useEffect(load, [load]);

  const patch = async (u: User, body: Partial<{ role: string; disabled: boolean }>) => {
    try {
      await api.patch(`/api/users/${u.id}`, body);
      load();
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Error");
    }
  };
  const remove = async (u: User) => {
    if (!confirm(`¿Borrar a ${u.username}? Sus fichas pasan a tu cuenta.`)) return;
    await api.del(`/api/users/${u.id}`);
    toast("Usuario borrado");
    load();
  };

  return (
    <div className="stack">
      <div className="spread"><p className="muted small" style={{ margin: 0 }}>No hay registro abierto: solo el administrador crea cuentas. Las contraseñas iniciales son temporales y se cambian en el primer ingreso.</p><button className="primary" onClick={() => setCreating(true)}>＋ Nuevo usuario</button></div>
      <div className="card table-wrap" style={{ padding: 0 }}>
        <table>
          <thead><tr><th>Usuario</th><th>Rol</th><th>Estado</th><th>Último ingreso</th><th></th></tr></thead>
          <tbody>
            {users.map((u) => (
              <tr key={u.id}>
                <td><b>{u.display_name}</b> <span className="muted small">@{u.username}</span></td>
                <td>
                  <select value={u.role} disabled={u.id === me.id} onChange={(e) => patch(u, { role: e.target.value })} style={{ width: "auto" }} aria-label="Rol">
                    <option value="member">Miembro</option><option value="admin">Administrador</option>
                  </select>
                </td>
                <td>{u.disabled ? <span className="chip alert">Deshabilitado</span> : u.must_change_password ? <span className="chip">Clave temporal</span> : <span className="chip">Activo</span>}</td>
                <td className="small muted">{u.last_login && !u.last_login.startsWith("0001") ? new Date(u.last_login).toLocaleString("es-AR") : "nunca"}</td>
                <td style={{ whiteSpace: "nowrap" }}>
                  {u.id !== me.id && <>
                    <button className="ghost" onClick={() => setResetting(u)}>Resetear clave</button>
                    <button className="ghost" onClick={() => patch(u, { disabled: !u.disabled })}>{u.disabled ? "Habilitar" : "Deshabilitar"}</button>
                    <button className="ghost danger" onClick={() => remove(u)}>Borrar</button>
                  </>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {creating && <UserDialog onClose={() => setCreating(false)} onDone={() => { setCreating(false); load(); toast("Usuario creado"); }} />}
      {resetting && <UserDialog reset={resetting} onClose={() => setResetting(null)} onDone={() => { setResetting(null); load(); toast("Contraseña reseteada"); }} />}
    </div>
  );
}

function genPassword() {
  const a = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789";
  const r = crypto.getRandomValues(new Uint32Array(14));
  return Array.from(r, (x) => a[x % a.length]).join("") + "7";
}

function UserDialog({ reset, onClose, onDone }: { reset?: User; onClose: () => void; onDone: () => void }) {
  const [username, setUsername] = useState("");
  const [display, setDisplay] = useState("");
  const [role, setRole] = useState("member");
  const [password, setPassword] = useState(genPassword());
  const [error, setError] = useState("");

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      if (reset) await api.patch(`/api/users/${reset.id}`, { password });
      else await api.post("/api/users", { username, display_name: display, password, role });
      onDone();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Error");
    }
  };

  return (
    <Modal title={reset ? `Resetear la clave de ${reset.username}` : "Nuevo usuario"} onClose={onClose}>
      <form onSubmit={save} className="stack">
        {!reset && (
          <div className="form">
            <label>Usuario<input value={username} onChange={(e) => setUsername(e.target.value.toLowerCase())} required pattern="[a-z0-9][a-z0-9._\-]{2,31}" title="3 a 32: minúsculas, números, punto, guion" /></label>
            <label>Nombre visible<input value={display} onChange={(e) => setDisplay(e.target.value)} /></label>
            <label>Rol<select value={role} onChange={(e) => setRole(e.target.value)}><option value="member">Miembro</option><option value="admin">Administrador</option></select></label>
          </div>
        )}
        <label>Contraseña temporal
          <div className="row"><input value={password} onChange={(e) => setPassword(e.target.value)} required style={{ flex: 1, width: "auto", fontFamily: "monospace" }} /><button type="button" onClick={() => setPassword(genPassword())}>↻</button><button type="button" onClick={() => navigator.clipboard.writeText(password)}>Copiar</button></div>
          <span className="small">Pasásela por un canal seguro: la va a tener que cambiar al ingresar.</span>
        </label>
        {error && <div className="error" role="alert">{error}</div>}
        <div className="row"><button className="primary">{reset ? "Resetear" : "Crear"}</button><button type="button" onClick={onClose}>Cancelar</button></div>
      </form>
    </Modal>
  );
}
