#!/usr/bin/env bash
# Configuración única de GCP para health-hub. Idempotente: se puede volver a ejecutar.
#
#   ./deploy/setup-gcp.sh <PROJECT_ID> [usuario-admin]
#
# Ideal: un proyecto DEDICADO (son datos de salud). También funciona en un proyecto compartido:
# solo la cuenta de runtime de health-hub tiene acceso a Firestore y al bucket. Crea:
#   - Firestore (modo nativo) y un bucket GCS privado (acceso uniforme + bloqueo de acceso público)
#   - Secret Manager con la clave del admin inicial (generada al azar) y el token de /metrics
#   - Cuenta de runtime con permisos mínimos y despliegue sin claves desde GitHub (WIF)
set -euo pipefail

PROJECT_ID=${1:?uso: setup-gcp.sh <PROJECT_ID> [usuario-admin]}
ADMIN=${2:-admin}
OWNER=${GITHUB_OWNER:-facundogirardi}
REPO=health-hub
REGION=${REGION:-us-central1}   # capa gratuita de Cloud Run, Firestore y Cloud Storage
AR_REPO=apps
POOL=github
PROVIDER=github
DEPLOYER=github-deployer
RUNTIME=health-hub-run
BUCKET="$PROJECT_ID-docs"
HERE=$(cd "$(dirname "$0")" && pwd)
POLICY="$HERE/cleanup-policy.json"
command -v cygpath >/dev/null && POLICY=$(cygpath -w "$POLICY")  # Git Bash en Windows

gcloud config set project "$PROJECT_ID" >/dev/null
NUMBER=$(gcloud projects describe "$PROJECT_ID" --format='value(projectNumber)')

echo "==> Habilitando APIs"
gcloud services enable run.googleapis.com artifactregistry.googleapis.com firestore.googleapis.com \
  storage.googleapis.com secretmanager.googleapis.com iam.googleapis.com \
  iamcredentials.googleapis.com sts.googleapis.com

echo "==> Firestore (nativo, $REGION)"
gcloud firestore databases describe --database '(default)' >/dev/null 2>&1 ||
  gcloud firestore databases create --location "$REGION" --type firestore-native

echo "==> Bucket privado gs://$BUCKET"
gcloud storage buckets describe "gs://$BUCKET" >/dev/null 2>&1 ||
  gcloud storage buckets create "gs://$BUCKET" --location "$REGION" --default-storage-class STANDARD \
    --uniform-bucket-level-access --public-access-prevention
# Los documentos borrados se pueden recuperar durante 7 días (soft delete).
gcloud storage buckets update "gs://$BUCKET" --soft-delete-duration 7d >/dev/null

echo "==> Artifact Registry ($AR_REPO) con limpieza de imágenes viejas"
gcloud artifacts repositories describe "$AR_REPO" --location "$REGION" >/dev/null 2>&1 ||
  gcloud artifacts repositories create "$AR_REPO" --repository-format docker --location "$REGION" \
    --description "Imagenes de health-hub"
gcloud artifacts repositories set-cleanup-policies "$AR_REPO" --location "$REGION" \
  --policy "$POLICY" --no-dry-run >/dev/null

echo "==> Cuentas de servicio"
for sa in "$DEPLOYER" "$RUNTIME"; do
  gcloud iam service-accounts describe "$sa@$PROJECT_ID.iam.gserviceaccount.com" >/dev/null 2>&1 ||
    gcloud iam service-accounts create "$sa" --display-name "$sa"
done
DEPLOYER_SA="$DEPLOYER@$PROJECT_ID.iam.gserviceaccount.com"
RUNTIME_SA="$RUNTIME@$PROJECT_ID.iam.gserviceaccount.com"

echo "==> Secretos"
new_secret() { # nombre, valor
  if ! gcloud secrets describe "$1" >/dev/null 2>&1; then
    gcloud secrets create "$1" --replication-policy automatic >/dev/null
    printf '%s' "$2" | gcloud secrets versions add "$1" --data-file=- >/dev/null
    echo "    $1 creado"
  fi
  gcloud secrets add-iam-policy-binding "$1" --member "serviceAccount:$RUNTIME_SA" \
    --role roles/secretmanager.secretAccessor >/dev/null
}
rand() { LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c "$1"; }
new_secret health-hub-admin-password "Hh-$(rand 16)-7"
new_secret health-hub-metrics-token "$(rand 40)"

echo "==> Permisos mínimos"
# Runtime: lee/escribe Firestore del proyecto y objetos SOLO de su bucket.
gcloud projects add-iam-policy-binding "$PROJECT_ID" --member "serviceAccount:$RUNTIME_SA" \
  --role roles/datastore.user --condition None >/dev/null
gcloud storage buckets add-iam-policy-binding "gs://$BUCKET" --member "serviceAccount:$RUNTIME_SA" \
  --role roles/storage.objectAdmin >/dev/null
# Deployer: desplegar Cloud Run, subir imágenes y "actuar como" la cuenta de runtime.
gcloud projects add-iam-policy-binding "$PROJECT_ID" --member "serviceAccount:$DEPLOYER_SA" \
  --role roles/run.admin --condition None >/dev/null
gcloud artifacts repositories add-iam-policy-binding "$AR_REPO" --location "$REGION" \
  --member "serviceAccount:$DEPLOYER_SA" --role roles/artifactregistry.writer >/dev/null
gcloud iam service-accounts add-iam-policy-binding "$RUNTIME_SA" \
  --member "serviceAccount:$DEPLOYER_SA" --role roles/iam.serviceAccountUser >/dev/null

echo "==> Workload Identity Federation (solo $OWNER/$REPO)"
gcloud iam workload-identity-pools describe "$POOL" --location global >/dev/null 2>&1 ||
  gcloud iam workload-identity-pools create "$POOL" --location global --display-name "GitHub Actions"
gcloud iam workload-identity-pools providers describe "$PROVIDER" --location global \
  --workload-identity-pool "$POOL" >/dev/null 2>&1 ||
  gcloud iam workload-identity-pools providers create-oidc "$PROVIDER" --location global \
    --workload-identity-pool "$POOL" --display-name "GitHub" \
    --issuer-uri "https://token.actions.githubusercontent.com" \
    --attribute-mapping "google.subject=assertion.sub,attribute.repository=assertion.repository" \
    --attribute-condition "assertion.repository == '$OWNER/$REPO'"
gcloud iam service-accounts add-iam-policy-binding "$DEPLOYER_SA" \
  --role roles/iam.workloadIdentityUser \
  --member "principalSet://iam.googleapis.com/projects/$NUMBER/locations/global/workloadIdentityPools/$POOL/attribute.repository/$OWNER/$REPO" >/dev/null

WIF="projects/$NUMBER/locations/global/workloadIdentityPools/$POOL/providers/$PROVIDER"

echo "==> Variables de GitHub Actions"
vars=(GCP_PROJECT_ID="$PROJECT_ID" GCP_REGION="$REGION" GCP_WIF_PROVIDER="$WIF"
  GCP_DEPLOYER_SA="$DEPLOYER_SA" GCP_RUNTIME_SA="$RUNTIME_SA" GCP_AR_REPO="$AR_REPO"
  GCS_BUCKET="$BUCKET" ADMIN_USERNAME="$ADMIN")
if gh auth status >/dev/null 2>&1; then
  for kv in "${vars[@]}"; do gh variable set "${kv%%=*}" -R "$OWNER/$REPO" -b "${kv#*=}"; done
  echo "Listo. Para desplegar: gh workflow run deploy -R $OWNER/$REPO"
else
  echo "Cargá estas variables en GitHub → Settings → Secrets and variables → Actions:"
  printf '    %s\n' "${vars[@]}"
fi
echo
echo "Clave inicial de '$ADMIN' (se pide cambiarla en el primer ingreso):"
echo "    gcloud secrets versions access latest --secret health-hub-admin-password --project $PROJECT_ID"
