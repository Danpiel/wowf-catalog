#!/usr/bin/env bash
# Writes the Secret wowf-secrets on hive (the Battle.net client and the site owners) and restarts the catalog so it
# reads it. It asks for the three values; the client secret is not shown while typed. The values reach kubectl on
# stdin, so they are not in the shell history or the process list, and nothing is written to disk.
#
#   deploy/set-secrets.sh              (KUBECTL=kubectl, KUBE_CONTEXT=hive)
#   deploy/set-secrets.sh --dry-run    (the server checks the Secret; nothing changes, nothing restarts)
#
# From Windows: wsl -d archlinux --exec bash /mnt/c/Users/danpi/Projects/Danpiel/wowf-catalog/deploy/set-secrets.sh
set -euo pipefail

kubectl=${KUBECTL:-kubectl}
context=${KUBE_CONTEXT:-hive}
ns=wowf
k() { "$kubectl" --context "$context" -n "$ns" "$@"; }

# A JSON string. printf is a builtin, so the value never becomes an argument of another program.
json() {
	local s=$1
	s=${s//\\/\\\\}
	s=${s//\"/\\\"}
	printf '"%s"' "$s"
}

read -rp "Battle.net client ID: " id
read -rsp "Battle.net client secret (not shown): " secret
echo
read -rp "Owners (BattleTag such as Name#1234 or account number; several separated by commas): " owners
# A pasted ID or secret often brings a space or a line end along; neither ever contains one.
id=${id//[[:space:]]/}
secret=${secret//[[:space:]]/}
if [[ -z $id || -z $secret || -z ${owners//[[:space:],]/} ]]; then
	echo "All three values are needed; nothing changed." >&2
	exit 1
fi

obj=$(printf '{"apiVersion":"v1","kind":"Secret","type":"Opaque","metadata":{"name":"wowf-secrets","namespace":"%s","labels":{"app":"wowf"}},"stringData":{"WOWF_BNET_CLIENT_ID":%s,"WOWF_BNET_CLIENT_SECRET":%s,"WOWF_OWNERS":%s}}' \
	"$ns" "$(json "$id")" "$(json "$secret")" "$(json "$owners")")

# replace, not apply: apply would keep a plain copy of the values in an annotation.
verb=create
if k get secret wowf-secrets >/dev/null 2>&1; then
	verb=replace
fi

if [[ ${1:-} == --dry-run ]]; then
	printf '%s' "$obj" | k "$verb" --dry-run=server -f - \
		-o go-template='{{range $k, $v := .data}}{{$k}}: {{len $v}} characters of base64{{"\n"}}{{end}}'
	echo "Dry run: the server accepted the Secret; nothing changed."
	exit 0
fi

printf '%s' "$obj" | k "$verb" -f -
k rollout restart deployment/wowf
k rollout status deployment/wowf --timeout=180s
echo "Done. Sign in at https://foreveraddons.danpiel.net/account"
