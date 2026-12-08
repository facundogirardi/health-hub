# health-hub

**Historia clínica familiar autoalojada**: estudios, PDFs, consultas, vacunas y métricas de salud (pasos, presión, sueño, peso, glucosa…) de cada persona de la familia, con usuarios y contraseñas, gráficos y exportación. Backend en **Go**, frontend en **React + TypeScript**, desplegado en **Cloud Run + Firestore + Cloud Storage** dentro de la capa gratuita de GCP.

[![ci](https://github.com/facundogirardi/health-hub/actions/workflows/ci.yml/badge.svg)](https://github.com/facundogirardi/health-hub/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white)
![TypeScript](https://img.shields.io/badge/TypeScript-React_19-3178C6?logo=typescript&logoColor=white)
![Cloud Run](https://img.shields.io/badge/Cloud_Run-Firestore_·_GCS-4285F4?logo=googlecloud&logoColor=white)

## Qué hace

| | |
|---|---|
| **Personas** | Fichas por persona (vos, pareja, hijos, padres): grupo sanguíneo, alergias, condiciones, medicación, obra social, contactos de emergencia. Se comparten con otros usuarios. |
| **Historia clínica** | Línea de tiempo de consultas, estudios, vacunas, cirugías, internaciones, recetas y diagnósticos, con profesional, institución y documentos adjuntos. |
| **Documentos** | Subida de PDFs e imágenes (arrastrar y soltar), visor integrado, categorías, detección de duplicados por SHA-256 y validación por *magic bytes*. |
| **Métricas** | 15 métricas con gráficos (small multiples, promedios semanales, rangos de referencia), carga manual y **importación desde Google Fit / Health Connect vía Google Takeout** (ZIP o CSV, encabezados en inglés o castellano), con vista previa antes de guardar. |
| **Exportación** | Métricas a CSV (Excel-friendly) o JSON por persona y rango de fechas. |
| **Administración** | Alta de usuarios (sin registro público), roles, reseteo de clave, deshabilitar; panel de estado con latencias p50/p95/p99, errores, uso de almacenamiento y log de auditoría; `/metrics` en formato Prometheus. |

> **¿Por qué Takeout y no la API de Google Fit?** Google discontinuó la Fitness REST API; Health Connect solo es accesible desde apps Android. El camino estable para sacar tus datos es [Google Takeout](https://takeout.google.com) → *Fit* (o el export de Health Connect), y subir el ZIP tal cual.

## Seguridad

Son datos de salud, así que la app está pensada para un grupo chico de confianza:

- Contraseñas con **argon2id**; política de complejidad; claves temporales que se cambian en el primer ingreso (incluido el admin inicial).
- Sesiones con token opaco en cookie `HttpOnly; Secure; SameSite=Strict`; en la base solo se guarda su SHA-256.
- **Bloqueo por fuerza bruta** por IP y por usuario; respuestas de tiempo constante para usuarios inexistentes.
- Protección CSRF por encabezado, CSP estricta, `X-Frame-Options`, `nosniff`, HSTS.
- Autorización por persona: un usuario solo ve las fichas de las que es miembro (404 si no).
- Archivos en un bucket **privado** (acceso uniforme, bloqueo de acceso público, *soft delete* 7 días), servidos solo a través de la API.
- **Aislamiento en GCP** (idealmente un proyecto dedicado): la única identidad con acceso a Firestore y al bucket es la cuenta de runtime de la app; cuentas de servicio con permisos mínimos, secretos en Secret Manager, despliegue sin claves con Workload Identity Federation limitado a este repo.
- Log de auditoría de logins, altas, bajas, subidas y borrados.

## Arquitectura

```mermaid
flowchart LR
  B[Navegador<br/>React + TS] -->|HTTPS · cookie de sesión| R[Cloud Run<br/>Go · escala a 0]
  R --> F[(Firestore<br/>usuarios · personas · historia · métricas)]
  R --> G[(Cloud Storage privado<br/>PDFs e imágenes)]
  R -. clave admin inicial .-> S[Secret Manager]
  GH[GitHub Actions] -->|WIF sin claves| AR[Artifact Registry] --> R
```

```
backend/                 Go 1.25, solo stdlib + SDKs de GCP
  cmd/server             configuración por variables de entorno
  internal/api           HTTP: rutas, middleware, auth, personas, documentos, métricas
  internal/auth          argon2id, tokens, rate limiting
  internal/fit           importación Google Takeout / CSV, exportación, estadísticas
  internal/store         interfaz Store: Firestore (prod) y memoria persistida (local)
  internal/blob          GCS (prod) y disco (local)
  internal/obs           métricas de la app (percentiles, Prometheus)
frontend/                React 19 + Vite + TypeScript, sin librerías de UI ni de gráficos
```

## Costo: USD 0/mes

| Recurso | Uso típico familiar | Capa gratuita |
|---|---|---|
| Cloud Run (us-central1, mín. 0 / máx. 1 instancia) | unos miles de pedidos/mes | 2 M pedidos, 180 k vCPU-s |
| Firestore | cientos de lecturas/día | 50 k lecturas y 20 k escrituras/día, 1 GiB |
| Cloud Storage (regional us-central1) | tope configurable `MAX_STORAGE_MB` = 4,5 GB | 5 GB |
| Secret Manager | 2 secretos | 6 versiones activas |
| Artifact Registry | política que conserva las últimas imágenes | 0,5 GB |

## Correr local

```bash
# backend (datos en ./data, sin GCP)
cd backend
ADMIN_USERNAME=admin ADMIN_PASSWORD='Elegi-una-clave-1' go run ./cmd/server

# frontend con recarga en caliente (proxy a :8080)
cd frontend && npm install && npm run dev   # http://localhost:5173
```

Con Docker: `docker build -t health-hub . && docker run -p 8080:8080 -e ADMIN_USERNAME=admin -e ADMIN_PASSWORD='Elegi-una-clave-1' health-hub`.

| Variable | Default | |
|---|---|---|
| `STORAGE` | `local` | `gcp` usa Firestore + GCS |
| `GCP_PROJECT`, `GCS_BUCKET`, `FIRESTORE_DATABASE` | | solo con `STORAGE=gcp` |
| `ADMIN_USERNAME`, `ADMIN_PASSWORD` | | crea el admin si no hay usuarios |
| `MAX_UPLOAD_MB` / `MAX_STORAGE_MB` | 20 / 4500 | límites de archivos |
| `METRICS_TOKEN` | | habilita `/metrics` con `Authorization: Bearer` |
| `SECURE_COOKIES` | `true` con `gcp` | |

## Desplegar en tu GCP

```bash
gcloud projects create mi-health-hub && gcloud billing projects link mi-health-hub --billing-account XXXX
./deploy/setup-gcp.sh mi-health-hub admin      # Firestore, bucket, secretos, IAM, WIF y variables de GitHub
gh workflow run deploy                          # o simplemente push a main
gcloud secrets versions access latest --secret health-hub-admin-password   # clave inicial
```

## Tests

`go test -race ./...` cubre el flujo completo (alta de usuarios, cambio de clave obligatorio, permisos entre usuarios, subida y descarga de PDFs, duplicados, importación de Takeout, exportación) y los controles de seguridad (CSRF, fuerza bruta, enumeración de usuarios, *path traversal*). La CI además compila el frontend con `tsc` estricto y prueba el contenedor.

## Licencia

MIT
