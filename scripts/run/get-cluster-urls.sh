#!/usr/bin/env bash
set -euo pipefail

echo "=== Grafana ==="
kubectl get svc,ingress -A -l app.kubernetes.io/name=grafana 2>/dev/null || kubectl get svc -A | grep -i grafana || true
GRAFANA_PASS=$(kubectl get secret -A -l app.kubernetes.io/name=grafana -o jsonpath='{.items[0].data.admin-password}' 2>/dev/null | base64 -d 2>/dev/null || true)
if [ -n "${GRAFANA_PASS}" ]; then
  echo "Grafana admin password: ${GRAFANA_PASS}"
else
  echo "Grafana admin password: (not found in default secret)"
fi

echo ""
echo "=== ArgoCD ==="
kubectl get svc,ingress -n argocd 2>/dev/null || kubectl get svc -A | grep -i argocd || true
ARGOCD_PASS=$(kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' 2>/dev/null | base64 -d 2>/dev/null || true)
if [ -n "${ARGOCD_PASS}" ]; then
  echo "ArgoCD admin password: ${ARGOCD_PASS}"
else
  echo "ArgoCD admin password: (argocd-initial-admin-secret not found)"
fi
