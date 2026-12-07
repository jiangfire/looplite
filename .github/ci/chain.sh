#!/usr/bin/env bash
# The chain of the platform, driven against the binary that ships.
#
# The Go test of the job drives the same chain in-process; this script drives
# the binary over a real socket: the same routes, the same store, a real
# login, a real token and a real manual gate. It proves that what the
# continuous integration ships is what the chain runs on.
#
# The account of the chain is created by the Go test of the same job, in the
# same database and under the same keyring.
set -euo pipefail

binary="${1:?the path of the looplite binary is required}"
port="${LOOPLITE_CI_PORT:-18080}"
base="http://127.0.0.1:${port}"
work="$(mktemp -d)"
cookie="${work}/cookies.txt"
login="${LOOPLITE_E2E_ACCOUNT:-chain-human}"
password="${LOOPLITE_E2E_PASSWORD:-chain-password}"

# The answers are JSON; python reads them. The runner has python3, a machine
# that has only python works as well.
python_bin=""
for candidate in python3 python; do
  if command -v "${candidate}" >/dev/null 2>&1 && "${candidate}" --version >/dev/null 2>&1; then
    python_bin="${candidate}"
    break
  fi
done
if [[ -z "${python_bin}" ]]; then
  echo "no python on the machine: the chain script reads its answers with it" >&2
  exit 1
fi

cleanup() {
  if [[ -n "${server_pid:-}" ]]; then
    kill "${server_pid}" 2>/dev/null || true
    wait "${server_pid}" 2>/dev/null || true
  fi
}
trap cleanup EXIT

# call sends one request, checks the status and leaves the answer in
# ${work}/answer.json.
call() {
  local method="$1" path="$2" want="$3" body="${4:-}" auth="${5:-}"
  local args=(-sS -o "${work}/answer.json" -w '%{http_code}' -X "${method}"
    -H 'Content-Type: application/json' -H "Origin: ${base}")
  case "${auth}" in
    token) args+=(-H "Authorization: Bearer ${token}") ;;
    human) args+=(-b "${cookie}" -c "${cookie}") ;;
  esac
  if [[ -n "${body}" ]]; then
    args+=(--data-binary "${body}")
  fi
  local status
  status="$(curl "${args[@]}" "${base}${path}")"
  if [[ "${status}" != "${want}" ]]; then
    echo "${method} ${path} answered ${status}, want ${want}" >&2
    cat "${work}/answer.json" >&2
    exit 1
  fi
}

# field reads one field of the answer; the path walks the decoded answer.
field() {
  "${python_bin}" -c '
import json, sys
value = json.load(open(sys.argv[1]))
for part in sys.argv[2].split("."):
    value = value[part]
print("" if value is None else value)
' "${work}/answer.json" "$1"
}

# count reads the length of a list of the answer.
count() {
  "${python_bin}" -c '
import json, sys
value = json.load(open(sys.argv[1]))
for part in sys.argv[2].split("."):
    value = value[part]
print(len(value))
' "${work}/answer.json" "$1"
}

# events reads the types of the timeline, joined.
events() {
  "${python_bin}" -c '
import json, sys
answer = json.load(open(sys.argv[1]))
print(",".join(event["type"] for event in answer["events"]))
' "${work}/answer.json"
}

"${binary}" -addr "127.0.0.1:${port}" >"${work}/server.log" 2>&1 &
server_pid=$!

for _ in $(seq 1 50); do
  if curl -fsS "${base}/api/health" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done
curl -fsS "${base}/api/health" >/dev/null

# The human signs in.
call POST /api/auth/password 200 \
  "{\"login\":\"${login}\",\"password\":\"${password}\"}" human

# The human mints the token of the agent.
call POST /api/auth/tokens 201 '{"name":"chain"}' human
token="$(field 'plaintext')"
if [[ -z "${token}" || "${token}" == "null" ]]; then
  echo "the minted token is empty" >&2
  exit 1
fi

# The human opens the work order.
call POST /api/work-orders 201 '{
  "projectId": "chain-binary",
  "title": "the chain of the shipped binary",
  "requirement": "run the chain from the open work order to the finished one",
  "acceptance": [{"id": "chain-acceptance-1", "title": "the chain ends in a finished work order", "required": true}]
}' human
id="$(field 'workOrder.id')"
version="$(field 'workOrder.version')"

# The agent claims the work order.
call POST "/api/work-orders/${id}/claim" 200 "{\"expectedVersion\":${version}}" token
version="$(field 'workOrder.version')"

# The agent starts the work and registers what it delivers.
call PATCH "/api/work-orders/${id}" 200 \
  "{\"expectedVersion\":${version},\"action\":\"start\",\"body\":\"the work begins\"}" token
version="$(field 'workOrder.version')"
call PATCH "/api/work-orders/${id}" 200 \
  "{\"expectedVersion\":${version},\"action\":\"output\",\"outputs\":[{\"kind\":\"doc\",\"title\":\"the report of the chain\",\"url\":\"https://example.invalid/chain-report\"}]}" token
version="$(field 'workOrder.version')"

# The agent files its self-evaluation and submits the work.
call POST "/api/work-orders/${id}/submit" 200 \
  "{\"expectedVersion\":${version},\"acceptanceResults\":[{\"acceptanceId\":\"chain-acceptance-1\",\"verdict\":\"pass\",\"note\":\"the chain ran through every step\"}]}" token
version="$(field 'workOrder.version')"

# The gate refuses a token: the agent may not judge its own work.
call POST "/api/work-orders/${id}/review" 403 \
  "{\"expectedVersion\":${version},\"decision\":\"approve\"}" token

# The human approves at the manual gate.
call POST "/api/work-orders/${id}/review" 200 \
  "{\"expectedVersion\":${version},\"decision\":\"approve\",\"note\":\"the chain holds\",\"acceptanceResults\":[{\"acceptanceId\":\"chain-acceptance-1\",\"verdict\":\"pass\",\"note\":\"seen and accepted\"}]}" human

# The state that is left behind is the result of the chain.
call GET "/api/work-orders/${id}" 200 "" token
status="$(field 'workOrder.status')"
final_version="$(field 'workOrder.version')"
events="$(events)"
results="$(count 'acceptanceResults')"
outputs="$(count 'workOrder.outputs')"
review="$(field 'workOrder.review.decision')"

if [[ "${status}" != "done" ]]; then
  echo "the work order is ${status}, want done" >&2
  exit 1
fi
if [[ "${final_version}" != "6" ]]; then
  echo "the work order is at version ${final_version}, want 6" >&2
  exit 1
fi
if [[ "${events}" != "claim,start,submit,approve" ]]; then
  echo "the timeline holds ${events}, want claim,start,submit,approve" >&2
  exit 1
fi
if [[ "${results}" != "2" || "${outputs}" != "1" || "${review}" != "approved" ]]; then
  echo "the chain left ${results} verdicts, ${outputs} outputs and a ${review} gate" >&2
  exit 1
fi

echo "the binary served the chain: status=${status} version=${final_version} events=${events}"

# The issue chain: file an issue, derive a work order from it and trace the
# pair through the issueId filter. The project "chain-issue" is a seed of
# the Go test, like "chain-binary" — its own prefix keeps the segments from
# leaking into each other.
call POST /api/issues 201 '{
  "projectId": "chain-issue",
  "title": "the issue that files the chain",
  "description": "file an issue, derive a work order from it and trace the pair"
}' human
issue_id="$(field 'issue.id')"
echo "issue chain: filed ${issue_id}"

call POST /api/work-orders 201 '{
  "projectId": "chain-issue",
  "title": "derived from the chain issue",
  "issueId": "'"${issue_id}"'",
  "acceptance": [{"id": "chain-issue-acceptance-1", "title": "the derived order exists", "required": true}]
}' human
derived_id="$(field 'workOrder.id')"
echo "issue chain: derived ${derived_id} from it"

# A decoy in the same project that carries no issue: the filter must skip it.
call POST /api/work-orders 201 '{
  "projectId": "chain-issue",
  "title": "a decoy without the issue"
}' human

call GET "/api/work-orders?issueId=${issue_id}" 200 "" human
traced_total="$(field 'total')"
traced_id="$("${python_bin}" -c '
import json, sys
answer = json.load(open(sys.argv[1]))
orders = answer["orders"]
print(orders[0]["id"] if orders else "")
' "${work}/answer.json")"
if [[ "${traced_total}" != "1" || "${traced_id}" != "${derived_id}" ]]; then
  echo "the issue trace holds total=${traced_total} first=${traced_id}, want only ${derived_id}" >&2
  exit 1
fi

echo "the binary served the issue chain: issue=${issue_id} derived=${derived_id} traced=${traced_total}"
