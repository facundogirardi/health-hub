import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "../api";
import { useApp } from "../App";
import type { Member, Person } from "../types";

export function Sharing({ person }: { person: Person }) {
  const { user, toast, go, reloadPersons } = useApp();
  const [members, setMembers] = useState<Member[]>([]);
  const [username, setUsername] = useState("");
  const [error, setError] = useState("");
  const isOwner = person.owner_id === user.id;

  const load = useCallback(() => { api.get<Member[]>(`/api/persons/${person.id}/members`).then(setMembers); }, [person.id]);
  useEffect(load, [load]);

  const add = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      await api.post(`/api/persons/${person.id}/members`, { username });
      setUsername("");
      toast("Ficha compartida");
      load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Error");
    }
  };

  const remove = async (m: Member) => {
    const self = m.id === user.id;
    if (!confirm(self ? "¿Dejar de ver esta ficha?" : `¿Quitarle el acceso a ${m.display_name}?`)) return;
    await api.del(`/api/persons/${person.id}/members/${m.id}`);
    if (self) { await reloadPersons(); go("/"); } else load();
  };

  const removePerson = async () => {
    if (prompt(`Esto borra la ficha de ${person.name} con TODA su historia clínica, documentos y métricas. Escribí BORRAR para confirmar.`) !== "BORRAR") return;
    await api.del(`/api/persons/${person.id}`);
    await reloadPersons();
    toast("Ficha borrada");
    go("/");
  };

  return (
    <div className="stack" style={{ maxWidth: 720 }}>
      <div className="card">
        <h2>Quién puede ver y editar esta ficha</h2>
        <table><tbody>
          {members.map((m) => (
            <tr key={m.id}>
              <td><b>{m.display_name}</b> <span className="muted small">@{m.username}</span></td>
              <td>{m.owner ? <span className="chip">Creó la ficha</span> : <span className="chip">Puede ver y editar</span>}</td>
              <td className="num">{!m.owner && (isOwner || m.id === user.id) && <button className="ghost danger" onClick={() => remove(m)}>{m.id === user.id ? "Salir" : "Quitar"}</button>}</td>
            </tr>
          ))}
        </tbody></table>
      </div>
      {isOwner && (
        <form className="card stack" onSubmit={add}>
          <h2 style={{ margin: 0 }}>Compartir con otro usuario</h2>
          <p className="muted small" style={{ margin: 0 }}>Por ejemplo, con tu pareja para que también cargue los estudios de los chicos. Tiene que tener una cuenta (la crea el administrador).</p>
          <div className="row"><input placeholder="Usuario" value={username} onChange={(e) => setUsername(e.target.value)} required style={{ maxWidth: 260 }} /><button className="primary">Compartir</button></div>
          {error && <div className="error">{error}</div>}
        </form>
      )}
      {isOwner && (
        <div className="card" style={{ borderColor: "var(--danger)" }}>
          <h2>Zona de peligro</h2>
          <button className="danger" onClick={removePerson}>Borrar la ficha y todos sus datos</button>
        </div>
      )}
    </div>
  );
}
