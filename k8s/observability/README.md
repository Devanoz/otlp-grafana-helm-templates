# Observability Stack

This directory contains a local Kubernetes setup for the Grafana LGTM stack. It works with Rancher Desktop or Minikube.

- Loki for logs
- Grafana for dashboards and exploration
- Tempo for traces
- Mimir for metrics
- Alloy for Kubernetes log collection and OTLP forwarding

The deprecated `lgtm-distributed` umbrella chart is intentionally not used. Each component is installed from the official Grafana Helm repository with its own values file.

## Prerequisites

Install:

- kubectl
- Helm

For Rancher Desktop, make sure Kubernetes is enabled and your context is active:

```sh
kubectl config current-context
kubectl cluster-info
```

For Minikube, start the local cluster with `./scripts/minikube-up.sh`.

## Install

Install or upgrade the stack:

```sh
./scripts/observability-install.sh
```

The script installs all releases into the `staging` namespace. Override the namespace with:

```sh
OBS_NAMESPACE=my-observability ./scripts/observability-install.sh
```

## Access Grafana

Forward Grafana to your machine:

```sh
./scripts/observability-forward.sh
```

Open `http://localhost:3000`.

Default local credentials:

- Username: `admin`
- Password: `admin`

## Validate

Check pods:

```sh
kubectl -n staging get pods
```

Render manifests without installing:

```sh
helm template loki grafana/loki --version 7.0.0 -n staging -f k8s/observability/loki-values.yaml
helm template tempo grafana/tempo --version 1.24.4 -n staging -f k8s/observability/tempo-values.yaml
helm template mimir grafana/mimir-distributed --version 6.0.6 -n staging -f k8s/observability/mimir-values.yaml
helm template alloy grafana/alloy --version 1.9.0 -n staging -f k8s/observability/alloy-values.yaml
helm template grafana grafana/grafana --version 10.5.15 -n staging -f k8s/observability/grafana-values.yaml
```

## Notes

This setup is for local development only. Storage is intentionally ephemeral and replica counts are low for Minikube.
