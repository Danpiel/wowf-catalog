#!/usr/bin/env bash
# Puts the catalog on hive: once, and again when something in deploy/ changes. Code changes need nothing: the pod's
# launcher pulls the build CI publishes for every new commit of main, tests it and switches to it.
#
#   deploy/apply.sh                      (KUBECTL=kubectl, KUBE_CONTEXT=hive)
#
# Battle.net sign-in needs the Secret wowf-secrets, made by hand once (it is never in this repository), then a
# restart of the pod so it reads it (kubectl -n wowf rollout restart deployment/wowf):
#
#   kubectl -n wowf create secret generic wowf-secrets --from-literal=WOWF_BNET_CLIENT_ID=... \
#     --from-literal=WOWF_BNET_CLIENT_SECRET=... --from-literal=WOWF_OWNERS='Name#1234'
#
# deploy/set-secrets.sh does both: it asks for the values and writes them without putting them on a command line.
set -euo pipefail
cd "$(dirname "$0")"

KUBECTL=${KUBECTL:-kubectl}
CTX=${KUBE_CONTEXT:-hive}
k() { "$KUBECTL" --context "$CTX" "$@"; }

sum=$(sha256sum launcher.sh | cut -c1-16)

k create namespace wowf --dry-run=client -o yaml | k apply -f -
k -n wowf create configmap wowf-launcher --from-file=launcher.sh --dry-run=client -o yaml | k apply -f -
sed "s/@LAUNCHER_SHA@/$sum/" k8s/wowf.yaml | k apply -f -
k -n wowf rollout status deployment/wowf --timeout=420s
