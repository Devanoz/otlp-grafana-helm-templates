#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NAMESPACE="${OBS_NAMESPACE:-staging}"

ORDER_RELEASE_NAME="${ORDER_SERVICE_RELEASE:-order-service}"
ORDER_IMAGE_REPOSITORY="${ORDER_SERVICE_IMAGE_REPOSITORY:-order-service}"
ORDER_IMAGE_TAG="${ORDER_SERVICE_IMAGE_TAG:-local}"

PAYMENT_RELEASE_NAME="${PAYMENT_SERVICE_RELEASE:-payment-service}"
PAYMENT_IMAGE_REPOSITORY="${PAYMENT_SERVICE_IMAGE_REPOSITORY:-payment-service}"
PAYMENT_IMAGE_TAG="${PAYMENT_SERVICE_IMAGE_TAG:-local}"
RESTARTED_AT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

if ! command -v docker >/dev/null 2>&1; then
  echo "docker is not installed. Install Docker or enable Rancher Desktop before building services." >&2
  exit 1
fi

if ! command -v helm >/dev/null 2>&1; then
  echo "helm is not installed. Install Helm before deploying services." >&2
  exit 1
fi

if ! command -v kubectl >/dev/null 2>&1; then
  echo "kubectl is not installed. Install kubectl before deploying services." >&2
  exit 1
fi

docker build -t "${PAYMENT_IMAGE_REPOSITORY}:${PAYMENT_IMAGE_TAG}" "${ROOT_DIR}/payment-service"
docker build -t "${ORDER_IMAGE_REPOSITORY}:${ORDER_IMAGE_TAG}" "${ROOT_DIR}/order-service"

kubectl create namespace "${NAMESPACE}" --dry-run=client -o yaml | kubectl apply -f -

helm upgrade --install "${PAYMENT_RELEASE_NAME}" "${ROOT_DIR}/k8s/payment-service" \
  --namespace "${NAMESPACE}" \
  --set image.repository="${PAYMENT_IMAGE_REPOSITORY}" \
  --set image.tag="${PAYMENT_IMAGE_TAG}" \
  --set image.pullPolicy=IfNotPresent \
  --set-string podAnnotations.restartedAt="${RESTARTED_AT}"

helm upgrade --install "${ORDER_RELEASE_NAME}" "${ROOT_DIR}/k8s/order-service" \
  --namespace "${NAMESPACE}" \
  --set image.repository="${ORDER_IMAGE_REPOSITORY}" \
  --set image.tag="${ORDER_IMAGE_TAG}" \
  --set image.pullPolicy=IfNotPresent \
  --set-string podAnnotations.restartedAt="${RESTARTED_AT}"

kubectl -n "${NAMESPACE}" rollout status "deployment/${PAYMENT_RELEASE_NAME}" --timeout=180s
kubectl -n "${NAMESPACE}" rollout status "deployment/${ORDER_RELEASE_NAME}" --timeout=180s
kubectl -n "${NAMESPACE}" get pods -l "app.kubernetes.io/instance in (${PAYMENT_RELEASE_NAME},${ORDER_RELEASE_NAME})"
