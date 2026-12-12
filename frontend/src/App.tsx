import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { api, ApiError, setUnauthorizedHandler } from "./api";
import type { Meta, Person, User } from "./types";
import { Login } from "./pages/Login";
import { ChangePassword } from "./pages/ChangePassword";
import { PersonPage } from "./pages/PersonPage";
import { PersonForm } from "./pages/PersonForm";
import { Admin } from "./pages/Admin";
import { Home } from "./pages/Home";

interface Ctx {
  user: User;
  meta: Meta;
  persons: Person[];
  reloadPersons: () => Promise<void>;
  toast: (msg: string) => void;
  go: (hash: string) => void;
}

const AppCtx = createContext<Ctx | null>(null);
export const useApp = () => useContext(AppCtx)!;

export const COLORS = ["#0f766e", "#257de0", "#6a4ce2", "#c2410c", "#be185d", "#4d7c0f", "#0369a1", "#a16207"];
export const personColor = (p: Person, i = 0) => p.color || COLORS[i % COLORS.length];

export function Logo() {
  return (
    <svg viewBox="0 0 32 32" aria-hidden="true">
      <rect width="32" height="32" rx="8" fill="#0f766e" />
      <path d="M13 7h6v6h6v6h-6v6h-6v-6H7v-6h6z" fill="#fff" />
    </svg>
  );
}

function useHash() {
  const [hash, setHash] = useState(location.hash.slice(1) || "/");
  useEffect(() => {
    const f = () => setHash(location.hash.slice(1) || "/");
    addEventListener("hashchange", f);
    return () => removeEventListener("hashchange", f);
  }, []);
  return hash;
}

export function App() {
  const [user, setUser] = useState<User | null | undefined>(undefined);
  const [meta, setMeta] = useState<Meta | null>(null);
  const [persons, setPersons] = useState<Person[]>([]);
  const [personsLoaded, setPersonsLoaded] = useState(false);
  const [toastMsg, setToast] = useState("");
  const [menu, setMenu] = useState(false);
  const hash = useHash();

  const toast = useCallback((m: string) => {
    setToast(m);
    setTimeout(() => setToast(""), 3500);
  }, []);

  useEffect(() => {
    setUnauthorizedHandler(() => setUser(null));
    api.get<Meta>("/api/meta").then(setMeta);
    api.get<User>("/api/auth/me").then(setUser).catch(() => setUser(null));
  }, []);

  const reloadPersons = useCallback(async () => {
    try {
      setPersons(await api.get<Person[]>("/api/persons"));
      setPersonsLoaded(true);
    } catch (e) {
      if (!(e instanceof ApiError && e.status === 403)) throw e;
    }
  }, []);

  useEffect(() => {
    if (user && !user.must_change_password) reloadPersons();
  }, [user, reloadPersons]);

  useEffect(() => setMenu(false), [hash]);

  if (user === undefined || !meta) return <div className="center"><div className="spinner" /></div>;
  if (user === null) return <Login onLogin={setUser} />;
  if (user.must_change_password) return <div className="login-wrap"><div className="card login"><ChangePassword user={user} onDone={setUser} forced /></div></div>;

  const go = (h: string) => { location.hash = h; };
  const logout = async () => {
    await api.post("/api/auth/logout");
    setUser(null);
    setPersons([]);
    setPersonsLoaded(false);
    location.hash = "/";
  };

  if (!personsLoaded) return <div className="center"><div className="spinner" /></div>;

  // Quien no es administrador y tiene una sola ficha entra directo a ella, sin elegir persona.
  const admin = user.role === "admin";
  const single = !admin && persons.length === 1 ? persons[0] : null;
  const parts = hash.split("/").filter(Boolean);
  let page: React.ReactNode;
  if (parts[0] === "p" && parts[1]) page = <PersonPage key={parts[1]} id={parts[1]} tab={parts[2] ?? "resumen"} action={parts[3]} />;
  else if (parts[0] === "nueva-persona" && admin) page = <PersonForm />;
  else if (parts[0] === "admin" && user.role === "admin") page = <Admin tab={parts[1] ?? "estado"} />;
  else if (parts[0] === "cuenta") page = <div className="card" style={{ maxWidth: 480 }}><ChangePassword user={user} onDone={(u) => { setUser(u); toast("Contraseña actualizada"); }} /></div>;
  else if (single) page = <PersonPage key={single.id} id={single.id} tab="resumen" />;
  else page = <Home />;

  return (
    <AppCtx.Provider value={{ user, meta, persons, reloadPersons, toast, go }}>
      <div className="layout">
        <aside className={"sidebar" + (menu ? " open" : "")} aria-label="Navegación">
          <div className="brand"><Logo /> Health Hub</div>
          {!single && <a className={"nav-item" + (parts.length === 0 ? " active" : "")} href="#/">🏠 Inicio</a>}
          <div className="nav-title">{single ? "Mi ficha" : "Personas"}</div>
          {persons.map((p, i) => (
            <a key={p.id} href={single ? "#/" : `#/p/${p.id}`} className={"nav-item" + (parts[1] === p.id || (single && parts.length === 0) ? " active" : "")}>
              <span className="avatar" style={{ background: personColor(p, i) }}>{p.name.slice(0, 1).toUpperCase()}</span>
              <span>
                {p.name}
                {p.relation && <div className="small muted">{p.relation}</div>}
              </span>
            </a>
          ))}
          {admin && <a className="nav-item" href="#/nueva-persona">＋ Agregar persona</a>}
          <div className="bottom">
            {user.role === "admin" && <a className={"nav-item" + (parts[0] === "admin" ? " active" : "")} href="#/admin">⚙️ Administración</a>}
            <a className={"nav-item" + (parts[0] === "cuenta" ? " active" : "")} href="#/cuenta">🔑 Mi cuenta</a>
            <button className="nav-item" onClick={logout}>↩ Salir <span className="muted small">({user.username})</span></button>
          </div>
        </aside>
        <main className="content">
          <button className="menu-btn" onClick={() => setMenu(true)} aria-label="Abrir menú" style={{ marginBottom: 12 }}>☰ Menú</button>
          {page}
        </main>
      </div>
      {toastMsg && <div className="toast" role="status">{toastMsg}</div>}
    </AppCtx.Provider>
  );
}
