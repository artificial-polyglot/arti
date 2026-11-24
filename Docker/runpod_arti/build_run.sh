#!/bin/bash
set -e
set -x

if [ $# -ne 1 ]; then
    echo "usage: $0 version (e.g. v0.0.3)" >&2
    exit 1
fi
cd $GOPROJ
version="$1"
# The keys come from utility/secret (the Keychain on the Mac), read before the long build so a
# missing key stops the script early.  They are shell variables, not exported, so docker and
# run_request.py do not inherit them.  Tracing is off wherever a key is read or used, so it is not echoed.
set +x
runpod_key=$(go run ./utility/secret/arti_secret RUNPOD_API_KEY)
ntfy_token=$(go run ./utility/secret/arti_secret NTFY_API_TOKEN)
set -x
docker builder prune
docker build --platform linux/amd64 -f Docker/runpod_arti/Dockerfile -t runpod_arti .
docker login
docker tag runpod_arti garyngriswold/runpod_arti:${version}
docker push garyngriswold/runpod_arti:${version}
# Point the template and the serverless endpoint at the new image via the REST API v2 (v1 was
# retired 2026-11-15).  In v2 an endpoint keeps a copy of its template, so template edits no longer
# reach the endpoint; the endpoint must be updated itself.
set +x
image="{\"image\": \"garyngriswold/runpod_arti:${version}\"}"
curl --fail-with-body -sS -X PATCH "https://api.runpod.io/v2/templates/42n2voxks5" \
    -H "Authorization: Bearer ${runpod_key}" \
    -H "Content-Type: application/json" \
    -d "$image"
echo
curl --fail-with-body -sS -X PATCH "https://api.runpod.io/v2/serverless/fzfyyzux8a5dhi" \
    -H "Authorization: Bearer ${runpod_key}" \
    -H "Content-Type: application/json" \
    -d "$image"
echo
curl -d "build ${version} finished" https://ntfy.sh/arti2 \
    -H "Authorization: Bearer ${ntfy_token}"
set -x
sleep 60
#python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N1SKNSEC.yaml PROD
#python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2ATGMLT.yaml PROD
#python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2CCPBBS.yaml PROD
#python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2MGUPNG.yaml PROD
#python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2QAEBSP.yaml PROD
#python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2SHNOMF.yaml PROD
#python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2TTSXXX.yaml PROD
#python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2XNRPMS.yaml PROD
python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/P2LBEBTI.yaml PROD
set +x
curl -d "run pod ${version} finished" https://ntfy.sh/arti2 \
    -H "Authorization: Bearer ${ntfy_token}"

