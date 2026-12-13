# health-hub

**Historia clínica familiar autoalojada**: estudios, PDFs, consultas, vacunas y métricas de salud (pasos, presión, sueño, peso, glucosa…) de cada persona de la familia, con usuarios y contraseñas, gráficos y exportación. Backend en **Go**, frontend en **React + TypeScript**, desplegado en **Cloud Run + Firestore + Cloud Storage** dentro de la capa gratuita de GCP, con **app Android** nativa (Kotlin + Jetpack Compose).

[![ci](https://github.com/facundogirardi/health-hub/actions/workflows/ci.yml/badge.svg)](https://github.com/facundogirardi/health-hub/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)
![TypeScript](https://img.shields.io/badge/TypeScript-React_19-3178C6?logo=typescript&logoColor=white)
![Cloud Run](https://img.shields.io/badge/Cloud_Run-Firestore_·_GCS-4285F4?logo=googlecloud&logoColor=white)

🌐 **Web:** https://health-hub-copognmqpa-uc.a.run.app (requiere usuario: las cuentas las crea el administrador) · 📱 **App Android:** [descargar el APK](https://github.com/facundogirardi/health-hub/releases/latest/download/health-hub.apk)

## Objetivo

- Tener en un solo lugar, y bajo control propio, la **historia clínica de toda la familia**: estudios en PDF, consultas, medicación, vacunas y métricas de salud.
- Que cada persona entre con **su usuario y contraseña** y vea solo lo que se compartió con ella, desde la web o desde la **app Android**.
- Funcionar con **costo cero** en la capa gratuita de GCP (Cloud Run, Firestore y Cloud Storage).

## Qué hace

| | |
|---|---|
| **Personas** | Fichas por persona (vos, pareja, hijos, padres): grupo sanguíneo, alergias, condiciones, medicación, obra social, contactos de emergencia. Se comparten con otros usuarios. |
| **Historia clínica** | Línea de tiempo de consultas, estudios, vacunas, cirugías, internaciones, recetas y diagnósticos, con profesional, institución y documentos adjuntos. |
| **Recetas** | Carga manual de recetas: medicamento, droga, presentación, dosis, cómo tomarla, cantidad, médico, vigencia desde/hasta y la receta escaneada. **Alarmas de toma** (horarios y días de la semana, con atajo «cada N horas») y **aviso configurable N días antes** de que venza o de que empiece la receta, para pedir la próxima a tiempo. Botón *Renovar* que copia la receta con la vigencia siguiente. Los avisos pendientes aparecen en el inicio y en el resumen. Botón **Retirada** para marcar que se retiró de la farmacia (fecha, farmacia, cantidad, precio y pastillas que se suman al stock), con **historial de retiros y compras** y el gasto de los últimos 12 meses. Botón *Suspender* para dejar de tomarla sin borrarla (sin alarmas ni avisos). |
| **Venta libre** | Medicamentos sin receta que se toman seguido (aspirinetas, vitaminas, ibuprofeno…): sin vigencia ni aviso de receta, con las mismas **alarmas de toma**, el mismo **control de stock** y un **aviso N días antes de que se terminen** para comprar. *Compré* registra la compra en el historial y la suma al stock. |
| **Tomas de hoy** | En la pantalla principal (y en el resumen de cada ficha), las tomas del día. **Cada toma se descuenta sola del stock al llegar su horario**; con **«Tomé»** se puede marcar antes (y deshacer mientras no llegue el horario). Las que no tienen horario se dan por hechas al empezar el día. En la edición de la receta, **«Reiniciar retiros»** borra el historial de retiros y la deja otra vez pendiente de retirar (el stock no cambia). |
| **Acceso** | Los usuarios que no son administradores entran directo a su ficha después del login si tienen una sola (sin elegir persona ni «Agregar persona»). Si tienen varias compartidas, eligen. El administrador ve el listado y crea y comparte las fichas. |
| **Documentos** | Subida de PDFs e imágenes (arrastrar y soltar), visor integrado, categorías, detección de duplicados por SHA-256 y validación por *magic bytes*. |
| **Controles** | Botón *Cargar control* en el resumen: presión (máxima/mínima), peso, altura, pulso, glucemia, temperatura y saturación en un solo formulario, con el IMC calculado al momento. La altura se guarda en el tiempo (sirve para seguir el crecimiento de los chicos) y actualiza la ficha. |
| **Evolución** | Línea de tiempo por mes con las consultas, estudios y PDFs, y el promedio de cada medición con el cambio respecto del mes anterior. Arriba, gráficos de avance de peso, presión, altura y glucemia desde la primera medición. Filtros por tipo. |
| **Métricas** | 16 métricas con gráficos (small multiples, promedios semanales, rangos de referencia), carga manual y **importación desde Google Fit / Health Connect vía Google Takeout** (ZIP o CSV, encabezados en inglés o castellano), con vista previa antes de guardar. |
| **Exportación** | Métricas a CSV (Excel-friendly) o JSON por persona y rango de fechas. |
| **App Android** | Personas, resumen (alergias, medicación, contactos con llamada directa), **carga de controles** (presión, peso, altura, pulso, glucemia, temperatura y saturación, con IMC), historia clínica, recetas y venta libre con alarmas y avisos en el teléfono, retiros y compras con historial, **administración** para admins (alta de usuarios con clave temporal, roles, reseteo de clave, habilitar/deshabilitar, borrar, estado del servicio y auditoría), documentos (abrir y subir PDFs o fotos desde el teléfono) y gráficos de métricas. Usa el mismo usuario y la misma sesión segura que la web. |
| **Administración** | Alta de usuarios (sin registro público), roles, reseteo de clave, deshabilitar; panel de estado con latencias p50/p95/p99, errores, uso de almacenamiento y log de auditoría; `/metrics` en formato Prometheus. |

> **¿Por qué Takeout y no la API de Google Fit?** Google discontinuó la Fitness REST API; Health Connect solo es accesible desde apps Android. El camino estable para sacar tus datos es [Google Takeout](https://takeout.google.com) → *Fit* (o el export de Health Connect), y subir el ZIP tal cual.

## Cómo ingresar

La web está en https://health-hub-copognmqpa-uc.a.run.app. En el ingreso, **Recordarme en este dispositivo** guarda el usuario y mantiene la sesión 30 días (si no, vence a las 12 horas); la contraseña la guarda el navegador si aceptás cuando lo ofrece. La app Android siempre recuerda la sesión 30 días.

1. **El administrador crea el usuario.** No hay registro público: en la web, *Administración → Usuarios → Nuevo usuario* lo crea con una contraseña temporal.
2. **Primer ingreso.** Se entra en la URL del servicio de Cloud Run (`gcloud run services describe health-hub --region us-central1 --format='value(status.url)'`) con el usuario y la clave temporal, y la app obliga a elegir una clave nueva.
3. **Desde el teléfono.** Se instala la app Android (ver [App Android](#app-android)) y se entra con el mismo usuario y clave. Si el servidor es otro, se cambia en *Ajustes → Servidor*.
4. **Compartir.** Cada usuario ve sus personas y las que otros le compartieron (*Persona → Compartir*).

La clave inicial del administrador la genera `deploy/setup-gcp.sh` y queda en Secret Manager: `gcloud secrets versions access latest --secret health-hub-admin-password`.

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
  A[App Android<br/>Kotlin + Compose] -->|HTTPS · cookie de sesión| R
  GH[GitHub Actions] -->|WIF sin claves| AR[Artifact Registry] --> R
```

```
backend/                 Go 1.26, solo stdlib + SDKs de GCP
  cmd/server             configuración por variables de entorno
  internal/api           HTTP: rutas, middleware, auth, personas, documentos, métricas
  internal/auth          argon2id, tokens, rate limiting
  internal/fit           importación Google Takeout / CSV, exportación, estadísticas
  internal/store         interfaz Store: Firestore (prod) y memoria persistida (local)
  internal/blob          GCS (prod) y disco (local)
  internal/obs           métricas de la app (percentiles, Prometheus)
frontend/                React 19 + Vite + TypeScript, sin librerías de UI ni de gráficos
android/                 Kotlin + Jetpack Compose (Material 3), OkHttp, kotlinx.serialization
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

## App Android

**Instalar:** desde el teléfono, descargar [health-hub.apk](https://github.com/facundogirardi/health-hub/releases/latest/download/health-hub.apk), abrirlo y permitir *instalar apps de origen desconocido*. Requiere Android 8.0 o superior.

Cada cambio en `android/` que llega a `main` publica un release nuevo (`android-v1.0.<n>`) con el workflow [`android`](.github/workflows/android.yml). Si están cargados los secretos `ANDROID_KEYSTORE_B64`, `ANDROID_KEYSTORE_PASSWORD` y `ANDROID_KEY_ALIAS`, el APK sale firmado con la clave de release y las actualizaciones se instalan encima de la versión anterior. Sin esos secretos se firma con una clave de debug, y para actualizar hay que desinstalar la versión previa.

Para compilarla localmente hacen falta JDK 21 y el Android SDK (o Android Studio):

```bash
gradle -p android :app:assembleDebug     # android/app/build/outputs/apk/debug/
```

**Alarmas de recetas:** la app trae las recetas de todas las personas al abrirse y programa en el teléfono las alarmas de toma (notificación en cada horario, mientras la receta está vigente) y el aviso para pedir otra receta (a las 9 del día configurado). Funcionan sin conexión y se reprograman solas al reiniciar el teléfono o cambiar la hora. En Android 13+ pide permiso de notificaciones. Cada receta tiene un interruptor *Alarmas y avisos en este teléfono*, para que en una ficha compartida suenen solo en el teléfono de quien se ocupa. Al cerrar sesión se borran las alarmas y la copia local de las recetas.

La app guarda solo la cookie de sesión y, si hay recetas con alarmas, una copia de esas recetas en sus preferencias privadas (sin copia de seguridad). Los documentos que se abren se bajan a la caché privada de la app y se comparten con el visor mediante un `FileProvider`, sin permisos de almacenamiento.

## Tests

`go test -race ./...` cubre el flujo completo (alta de usuarios, cambio de clave obligatorio, permisos entre usuarios, subida y descarga de PDFs, duplicados, importación de Takeout, exportación) y los controles de seguridad (CSRF, fuerza bruta, enumeración de usuarios, *path traversal*). La CI además compila el frontend con `tsc` estricto y prueba el contenedor.

## Flujo de trabajo con Git

- `main` es la rama estable: siempre compila y pasa los tests.
- Cada cambio se hace en una rama corta que sale de `main`, con un prefijo según el tipo: `feat/`, `fix/`, `docs/` o `chore/`.
- Los commits son chicos y describen qué cambia y por qué (por ejemplo, `fix: redondeo de importes negativos`).
- Se abre un Pull Request contra `main`. GitHub Actions corre `gofmt`, `go vet`, los tests del backend con `-race`, el build del frontend y el build de la imagen Docker. Si el cambio toca `android/`, corre además el workflow `android`, que compila el APK. Se mergea solo con el CI en verde.

```bash
git switch main && git pull
git switch -c feat/mi-cambio
# cambios + tests; antes de subir, lo mismo que corre el CI:
cd backend && gofmt -l . && go vet ./... && go test -race ./... && cd ..
cd frontend && npm ci && npm run build && cd ..
gradle -p android :app:assembleDebug   # solo si tocaste la app (requiere el Android SDK)
git add -A && git commit -m "feat: descripción del cambio"
git push -u origin feat/mi-cambio
gh pr create --fill
```

Cuando el CI de `main` termina en verde, el workflow `deploy` construye la imagen y la publica en **Cloud Run** (servicio `health-hub`) sin pasos manuales. También se puede lanzar a mano desde *Actions → deploy → Run workflow*. Para volver atrás, se revierte el commit (`git revert`) y el pipeline despliega la versión anterior.

Los cambios en `android/` publican además un release `android-v1.0.<n>` con el APK.

## Licencia

MIT
