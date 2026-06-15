#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NAMESPACE="${OBS_NAMESPACE:-staging}"
RELEASE_NAME="${ORDER_SERVICE_RELEASE:-order-service}"
IMAGE_REPOSITORY="${ORDER_SERVICE_IMAGE_REPOSITORY:-order-service}"
IMAGE_TAG="${ORDER_SERVICE_IMAGE_TAG:-local}"

if ! command -v docker >/dev/null 2>&1; then
  echo "docker is not installed. Install Docker or enable Rancher Desktop before building order-service." >&2
  exit 1
fi

if ! command -v helm >/dev/null 2>&1; then
  echo "helm is not installed. Install Helm before deploying order-service." >&2
  exit 1
fi

if ! command -v kubectl >/dev/null 2>&1; then
  echo "kubectl is not installed. Install kubectl before deploying order-service." >&2
  exit 1
fi

docker build -t "${IMAGE_REPOSITORY}:${IMAGE_TAG}" "${ROOT_DIR}/order-service"

kubectl create namespace "${NAMESPACE}" --dry-run=client -o yaml | kubectl apply -f -

helm uninstall "${RELEASE_NAME}" --namespace "${NAMESPACE}" >/dev/null 2>&1 || true

helm upgrade --install "${RELEASE_NAME}" "${ROOT_DIR}/k8s/order-service" \
  --namespace "${NAMESPACE}" \
  --set image.repository="${IMAGE_REPOSITORY}" \
  --set image.tag="${IMAGE_TAG}" \
  --set image.pullPolicy=IfNotPresent

kubectl -n "${NAMESPACE}" rollout status "deployment/${RELEASE_NAME}" --timeout=180s
kubectl -n "${NAMESPACE}" get pods -l "app.kubernetes.io/instance=${RELEASE_NAME}"