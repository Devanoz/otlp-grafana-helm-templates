#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VALUES_DIR="${ROOT_DIR}/k8s/observability"
NAMESPACE="${OBS_NAMESPACE:-staging}"

if ! command -v helm >/dev/null 2>&1; then
  echo "helm is not installed. Install Helm before installing observability charts." >&2
  exit 1
fi

if ! command -v kubectl >/dev/null 2>&1; then
  echo "kubectl is not installed. Install kubectl before installing observability charts." >&2
  exit 1
fi

helm repo add grafana https://grafana.github.io/helm-charts >/dev/null 2>&1 || true
helm repo update grafana

kubectl create namespace "${NAMESPACE}" --dry-run=client -o yaml | kubectl apply -f -

helm upgrade --install loki grafana/loki \
  --version 7.0.0 \
  --namespace "${NAMESPACE}" \
  --values "${VALUES_DIR}/loki-values.yaml"

helm upgrade --install tempo grafana/tempo \
  --version 1.24.4 \
  --namespace "${NAMESPACE}" \
  --values "${VALUES_DIR}/tempo-values.yaml"

helm upgrade --install mimir grafana/mimir-distributed \
  --version 6.0.6 \
  --namespace "${NAMESPACE}" \
  --values "${VALUES_DIR}/mimir-values.yaml"

helm upgrade --install alloy grafana/alloy \
  --version 1.9.0 \
  --namespace "${NAMESPACE}" \
  --values "${VALUES_DIR}/alloy-values.yaml"

helm upgrade --install grafana grafana/grafana \
  --version 10.5.15 \
  --namespace "${NAMESPACE}" \
  --values "${VALUES_DIR}/grafana-values.yaml"

echo "Waiting for observability components to become available..."
kubectl -n "${NAMESPACE}" rollout status statefulset/loki --timeout=180s || true
kubectl -n "${NAMESPACE}" rollout status daemonset/alloy --timeout=180s || true
kubectl -n "${NAMESPACE}" rollout status deployment/grafana --timeout=180s || true

kubectl -n "${NAMESPACE}" get pods
