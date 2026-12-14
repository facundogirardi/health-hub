// Cliente de la API. Todas las escrituras llevan X-Requested-With (protección CSRF).

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

let onUnauthorized: () => void = () => {};
export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn;
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { "X-Requested-With": "health-hub" };
  let payload: BodyInit | undefined;
  if (body instanceof FormData) payload = body;
  else if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    payload = JSON.stringify(body);
  }
  const res = await fetch(path, { method, headers, body: payload, credentials: "same-origin" });
  if (res.status === 401 && !path.endsWith("/auth/login")) onUnauthorized();
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  const data = text ? JSON.parse(text) : undefined;
  if (!res.ok) throw new ApiError(res.status, data?.error ?? `Error ${res.status}`);
  return data as T;
}

export const api = {
  get: <T>(path: string) => request<T>("GET", path),
  post: <T>(path: string, body?: unknown) => request<T>("POST", path, body ?? {}),
  put: <T>(path: string, body: unknown) => request<T>("PUT", path, body),
  patch: <T>(path: string, body: unknown) => request<T>("PATCH", path, body),
  del: (path: string) => request<void>("DELETE", path),
};

export const fmtBytes = (n: number) =>
  n < 1024 ? `${n} B` : n < 1 << 20 ? `${(n / 1024).toFixed(0)} KB` : n < 1 << 30 ? `${(n / (1 << 20)).toFixed(1)} MB` : `${(n / (1 << 30)).toFixed(2)} GB`;

export const fmtDate = (iso: string) => {
  if (!iso) return "";
  const [y, m, d] = iso.slice(0, 10).split("-");
  return `${d}/${m}/${y}`;
};

/** Fecha y hora local como DD/MM/AAAA HH:MM. */
export const fmtDateTime = (iso: string) => {
  const d = new Date(iso);
  if (!iso || Number.isNaN(d.getTime()) || d.getFullYear() < 1900) return "";
  const p = (n: number) => String(n).padStart(2, "0");
  return `${p(d.getDate())}/${p(d.getMonth() + 1)}/${d.getFullYear()} ${p(d.getHours())}:${p(d.getMinutes())}`;
};

export const fmtNum = (v: number, dec = 0) =>
  v.toLocaleString("es-AR", { maximumFractionDigits: dec, minimumFractionDigits: 0 });

export const today = () => new Date(Date.now() - new Date().getTimezoneOffset() * 60000).toISOString().slice(0, 10);

export const daysAgo = (n: number) => {
  const d = new Date();
  d.setDate(d.getDate() - n);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 10);
};

export const RECORD_LABELS: Record<string, string> = {
  consulta: "Consulta", estudio: "Estudio", laboratorio: "Laboratorio", imagen: "Imagen",
  vacuna: "Vacuna", cirugia: "Cirugía", internacion: "Internación", receta: "Receta",
  urgencia: "Urgencia", otro: "Otro",
};

export const CATEGORY_LABELS: Record<string, string> = {
  estudio: "Estudio", laboratorio: "Laboratorio", imagen: "Imagen", receta: "Receta",
  informe: "Informe", certificado: "Certificado", vacunas: "Vacunas", otro: "Otro",
};

/** Cantidad de pastillas con mitades y cuartos: 0,5 → ½, 1,5 → 1½. */
export const fmtPills = (v: number) => {
  const whole = Math.floor(v + 1e-9);
  const frac = ({ 0: "", 25: "¼", 50: "½", 75: "¾" } as Record<number, string>)[Math.round((v - whole) * 100)];
  if (frac === undefined) return fmtNum(v, 2);
  return whole === 0 && frac ? frac : `${whole}${frac}`;
};
