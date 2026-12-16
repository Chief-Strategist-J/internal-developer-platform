#!/usr/bin/env bash
# Show whether the preview reaper is healthy: outbox drain, preview states, newest tick trace and pod log signals.
# Usage: scripts/test/verify-reaper.sh <namespace> <deployment>
# Required env: DATABASE_URL (read from .env when present), TEMPO_URL
# Optional env: WAIT_TICKS (default 3), TICK_SECONDS (reaper tick interval, default 60)
set -Eeuo pipefail

if [ "$#" -ne 2 ]; then
  echo "usage: $0 <namespace> <deployment>" >&2
  exit 2
fi
NAMESPACE="$1"
DEPLOYMENT="$2"
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
if [ -f "${REPO_ROOT}/.env" ]; then
  set -a
  . "${REPO_ROOT}/.env"
  set +a
fi
: "${DATABASE_URL:?DATABASE_URL is required}"
: "${TEMPO_URL:?TEMPO_URL is required, for example the Tempo query address}"

echo "--- outbox (pending | published)"
psql "${DATABASE_URL}" -At -F ' | ' -c "SET app.statement_scope='platform'; SELECT count(*) FILTER (WHERE published_at IS NULL), count(*) FILTER (WHERE published_at IS NOT NULL) FROM environment_management.outbox" | tail -1

echo "--- previews by state"
psql "${DATABASE_URL}" -At -c "SELECT state, count(*) FROM environment_management.ephemeral_previews GROUP BY state ORDER BY 1" | tr '\n' ' '
echo

echo "--- newest reaper tick trace"
TRACE_ID="$(curl -s --max-time 10 -G "${TEMPO_URL}/api/search" --data-urlencode 'q={ name = "environment-management.lifecycle.reaper.tick" }' --data-urlencode 'limit=12' | python3 -c "
import sys,json
t=sorted(json.load(sys.stdin).get('traces',[]), key=lambda x:-int(x['startTimeUnixNano']))
print(t[0]['traceID'] if t else '')")"
[ -n "${TRACE_ID}" ] || { echo "no reaper tick trace found in Tempo" >&2; exit 1; }
curl -s --max-time 10 "${TEMPO_URL}/api/traces/${TRACE_ID}" | python3 -c "
import sys,json
sp=[]
for b in json.load(sys.stdin).get('batches',[]):
    for k in ('instrumentationLibrarySpans','scopeSpans'):
        for ils in b.get(k,[]):
            for s in ils.get('spans',[]):
                sp.append((int(s['startTimeUnixNano']),s['name'],s.get('status',{}).get('message','')[:110]))
for _,n,m in sorted(sp): print(' ',n,'|',m)
print(len(sp),'spans')"

echo "--- recent reaper log lines"
for pod in $(kubectl -n "${NAMESPACE}" get pods -l "app.kubernetes.io/name=${DEPLOYMENT}" -o name); do
  kubectl -n "${NAMESPACE}" logs "${pod}" --since=5m 2>/dev/null | grep -a 'preview reap failed\|preview reaper iteration error' | tail -2 | cut -c1-320 || true
done
