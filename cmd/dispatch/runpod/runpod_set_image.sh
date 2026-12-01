#!/bin/bash
# Point the RunPod serverless endpoint at an image tag that Docker/build_image.sh has already pushed.
# Modal needs no such step: run_modal.sh is given the tag at run time.
#
#   cmd/dispatch/runpod/runpod_set_image.sh v0.1.151
#
# It uses RunPod's management API (api.runpod.io/v2), so RUNPOD_API_KEY needs serverless read/write
# there as well as access to api.runpod.ai, where run_request.py runs the jobs.  Only the endpoint is
# changed: in API v2 an endpoint keeps its own copy of its template, so the template is not updated.
# RUNPOD_ENDPOINT overrides the endpoint.  Running a tag again, e.g. an older one, rolls back.
set -euo pipefail

if [ $# -ne 1 ]; then
    echo "usage: $0 version (e.g. v0.1.151)" >&2
    exit 1
fi
version="$1"
endpoint="${RUNPOD_ENDPOINT:-gb0sb7j7fauouy}"
image="garyngriswold/runpod_arti:${version}"
repo="$(cd "$(dirname "$0")/../../.." && pwd)"

if ! docker manifest inspect "$image" >/dev/null 2>&1; then
    echo "not on Docker Hub: $image" >&2
    exit 1
fi

# The key is a shell variable, not exported, and the script never traces, so it is not echoed.
runpod_key=$(go -C "$repo" run ./utility/secret/arti_secret RUNPOD_API_KEY)
api="https://api.runpod.io/v2/serverless/${endpoint}"

if ! response=$(curl --fail-with-body -sS -X PATCH "$api" \
    -H "Authorization: Bearer ${runpod_key}" \
    -H "Content-Type: application/json" \
    -d "{\"image\": \"${image}\"}"); then
    echo "RunPod refused the update of endpoint ${endpoint}:" >&2
    echo "$response" | python3 -c 'import json,sys
try: print(json.load(sys.stdin).get("detail", "(no detail)"))
except Exception: print("(no detail)")' >&2
    exit 1
fi

now=$(curl --fail -sS "$api" -H "Authorization: Bearer ${runpod_key}" |
    python3 -c 'import json,sys; print(json.load(sys.stdin).get("image", ""))')
if [ "$now" != "$image" ]; then
    echo "endpoint ${endpoint} reports image '${now}', not ${image}" >&2
    exit 1
fi
echo "endpoint ${endpoint} now uses ${image}"
echo "workers started from now on use it; a worker busy with a job keeps the old image until it stops"
