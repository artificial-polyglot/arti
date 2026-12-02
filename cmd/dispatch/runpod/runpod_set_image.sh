#!/bin/bash
# Point the RunPod serverless endpoint at an image tag that Docker/build_image.sh has already pushed,
# then restart its workers so no job runs on the old image.  Modal needs no such step: run_modal.sh
# is given the tag at run time.
#
#   cmd/dispatch/runpod/runpod_set_image.sh v0.1.151
#
# It uses RunPod's management API (api.runpod.io/v2), so RUNPOD_API_KEY needs serverless read/write
# there as well as access to api.runpod.ai, where run_request.py runs the jobs.  Only the endpoint is
# changed: in API v2 an endpoint keeps its own copy of its template, so the template is not updated.
# RUNPOD_ENDPOINT overrides the endpoint.  Running a tag again, e.g. an older one, rolls back.
#
# Workers already started keep the image they started with, and an idle one takes the next job, so
# a new image is not used until they are gone.  The script sets the endpoint's max and min workers to
# 0, waits until RunPod reports no workers, and puts the old max and min back; the next job then
# starts a new worker (a cold start, while the image downloads).  If a job is running, the workers
# are left alone, because stopping them would stop that job: run the script again when it is done.
set -euo pipefail

if [ $# -ne 1 ]; then
    echo "usage: $0 version (e.g. v0.1.151)" >&2
    exit 1
fi
version="$1"
endpoint="${RUNPOD_ENDPOINT:-gb0sb7j7fauouy}"
image="garyngriswold/arti2:${version}"
repo="$(cd "$(dirname "$0")/../../.." && pwd)"

if ! docker manifest inspect "$image" >/dev/null 2>&1; then
    echo "not on Docker Hub: $image" >&2
    exit 1
fi

# The key is a shell variable, not exported, and the script never traces, so it is not echoed.
runpod_key=$(go -C "$repo" run ./utility/secret/arti_secret RUNPOD_API_KEY)
api="https://api.runpod.io/v2/serverless/${endpoint}"
health="https://api.runpod.ai/v2/${endpoint}/health"

# patch sends a JSON body to the endpoint, printing RunPod's reason if it refuses.
patch() {
    local response
    if ! response=$(curl --fail-with-body -sS -X PATCH "$api" \
        -H "Authorization: Bearer ${runpod_key}" \
        -H "Content-Type: application/json" \
        -d "$1"); then
        echo "RunPod refused the update of endpoint ${endpoint}:" >&2
        echo "$response" | python3 -c 'import json,sys
try: print(json.load(sys.stdin).get("detail", "(no detail)"))
except Exception: print("(no detail)")' >&2
        return 1
    fi
}

# field prints one value from the endpoint's settings, as JSON.
field() {
    curl --fail -sS "$api" -H "Authorization: Bearer ${runpod_key}" |
        python3 -c 'import json,sys; print(json.dumps(json.load(sys.stdin).get(sys.argv[1])))' "$1"
}

# health_count prints the sum of the health report's numbers in one section (jobs or workers).
health_count() {
    curl --fail -sS "$health" -H "Authorization: Bearer ${runpod_key}" |
        python3 -c 'import json,sys; print(sum(json.load(sys.stdin).get(sys.argv[1], {}).values()))' "$1"
}

patch "{\"image\": \"${image}\"}"
now=$(field image)
if [ "$now" != "\"${image}\"" ]; then
    echo "endpoint ${endpoint} reports image ${now}, not ${image}" >&2
    exit 1
fi
echo "endpoint ${endpoint} now uses ${image}"

busy=$(curl --fail -sS "$health" -H "Authorization: Bearer ${runpod_key}" |
    python3 -c 'import json,sys; j=json.load(sys.stdin); print(j["jobs"].get("inProgress",0) + j["workers"].get("running",0))')
if [ "$busy" != "0" ]; then
    echo "a job is running, so the workers were not restarted; idle workers may still run the old image." >&2
    echo "run this script again when the job is done." >&2
    exit 1
fi
if [ "$(health_count workers)" = "0" ]; then
    echo "no workers were started, so the next job starts one with ${image}"
    exit 0
fi

# Stop the workers by allowing none, then put the old limits back, whatever happens in between.
workers=$(field workers)
restore() {
    if patch "{\"workers\": ${workers}}"; then
        echo "workers restored to ${workers}"
    else
        echo "could not restore the workers; set them in the RunPod console to ${workers}" >&2
    fi
}
stopped=$(echo "$workers" | python3 -c 'import json,sys; w=json.load(sys.stdin); w["max"]=0; w["min"]=0; print(json.dumps(w))')
trap restore EXIT
patch "{\"workers\": ${stopped}}"
echo "stopping the endpoint's workers..."
for _ in $(seq 1 36); do
    if [ "$(health_count workers)" = "0" ]; then
        echo "the old workers are gone; the next job starts a new worker with ${image}"
        exit 0 # restore runs on exit
    fi
    sleep 5
done
echo "the workers had not stopped after 3 minutes; check the endpoint's Workers tab" >&2
exit 1
