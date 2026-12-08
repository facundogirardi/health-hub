import { useEffect } from "react";

export function Modal({ title, onClose, children, wide, actions }: { title: string; onClose: () => void; children: React.ReactNode; wide?: boolean; actions?: React.ReactNode }) {
  useEffect(() => {
    const f = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    addEventListener("keydown", f);
    return () => removeEventListener("keydown", f);
  }, [onClose]);
  return (
    <div className="backdrop" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className={"modal" + (wide ? " wide" : "")} role="dialog" aria-modal="true" aria-label={title}>
        <div className="modal-head">
          <h2>{title}</h2>
          <div className="row">
            {actions}
            <button className="ghost" onClick={onClose} aria-label="Cerrar">✕</button>
          </div>
        </div>
        {children}
      </div>
    </div>
  );
}
