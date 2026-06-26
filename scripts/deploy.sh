#!/usr/bin/env bash
#
# Build and deploy the wedding RSVP service to Cloud Run.
#
# Required env vars:
#   GCP_PROJECT
#   SHEET_ID, DRIVE_PARENT_FOLDER_ID, ALLOWED_ORIGIN, RSVP_DEADLINE,
#   UPLOAD_OPEN, UPLOAD_CLOSE, IP_HASH_SALT, GOOGLE_OAUTH_AUDIENCE
#
# Optional env vars (defaults shown):
#   GCP_REGION=europe-west1
#   SERVICE_NAME=rsvp-wedding
#   IMAGE=gcr.io/$GCP_PROJECT/$SERVICE_NAME:<timestamp>
#
# The service account JSON is delivered via Secret Manager.
# Create the secret once with:
#   gcloud secrets create rsvp-sa-json --data-file=path/to/sa.json --project=$GCP_PROJECT
# Update with:
#   gcloud secrets versions add rsvp-sa-json --data-file=path/to/sa.json --project=$GCP_PROJECT

set -euo pipefail

: "${GCP_PROJECT:?Set GCP_PROJECT to your GCP project ID}"
: "${GCP_REGION:=europe-west1}"
: "${SERVICE_NAME:=rsvp-wedding}"
: "${IMAGE:=gcr.io/${GCP_PROJECT}/${SERVICE_NAME}:$(date +%Y%m%d-%H%M%S)}"

required_vars=(
  SHEET_ID
  DRIVE_PARENT_FOLDER_ID
  ALLOWED_ORIGIN
  RSVP_DEADLINE
  UPLOAD_OPEN
  UPLOAD_CLOSE
  IP_HASH_SALT
  GOOGLE_OAUTH_AUDIENCE
)
missing=()
for v in "${required_vars[@]}"; do
  if [[ -z "${!v:-}" ]]; then missing+=("$v"); fi
done
if (( ${#missing[@]} > 0 )); then
  echo "Missing required env vars: ${missing[*]}" >&2
  exit 1
fi

cd "$(dirname "$0")/.."

echo "==> Building image ${IMAGE}"
gcloud builds submit \
  --project="${GCP_PROJECT}" \
  --tag="${IMAGE}" \
  --file=server/Dockerfile \
  .

echo "==> Deploying to Cloud Run"
gcloud run deploy "${SERVICE_NAME}" \
  --project="${GCP_PROJECT}" \
  --region="${GCP_REGION}" \
  --image="${IMAGE}" \
  --platform=managed \
  --allow-unauthenticated \
  --use-http2 \
  --concurrency=80 \
  --min-instances=0 \
  --max-instances=4 \
  --memory=512Mi \
  --cpu=1 \
  --set-secrets="GOOGLE_APPLICATION_CREDENTIALS_JSON=rsvp-sa-json:latest" \
  --set-env-vars="SHEET_ID=${SHEET_ID},DRIVE_PARENT_FOLDER_ID=${DRIVE_PARENT_FOLDER_ID},ALLOWED_ORIGIN=${ALLOWED_ORIGIN},RSVP_DEADLINE=${RSVP_DEADLINE},UPLOAD_OPEN=${UPLOAD_OPEN},UPLOAD_CLOSE=${UPLOAD_CLOSE},IP_HASH_SALT=${IP_HASH_SALT},GOOGLE_OAUTH_AUDIENCE=${GOOGLE_OAUTH_AUDIENCE}"

URL=$(gcloud run services describe "${SERVICE_NAME}" \
  --project="${GCP_PROJECT}" \
  --region="${GCP_REGION}" \
  --format='value(status.url)')
echo "==> Deployed: ${URL}"
echo "Smoke check:"
curl -sf "${URL}/healthz" | head -c 200; echo
