#!/bin/bash
# Deploy the arti Modal app, so the runner web page (web-cloudflare/runner) runs this image tag.
# The counterpart of cmd/dispatch/runpod/runpod_set_image.sh; run it after Docker/build_image.sh.
# run_modal.sh needs no deploy: it is given the image each time it runs.
#
#   cmd/dispatch/modal/modal_deploy.sh v0.1.152
#
# The first deploy prints the submit endpoint's URL; it stays the same on later deploys, and it is
# MODAL_SUBMIT_URL in web-cloudflare/runner/runner.js.  ARTI_REGISTRY_SECRET and ARTI_MODAL_GPU are
# passed through as in run_modal.sh.
set -euo pipefail

if [ $# -ne 1 ]; then
    echo "usage: $0 version (e.g. v0.1.152)" >&2
    exit 1
fi
ARTI_IMAGE="garyngriswold/runpod_arti:$1"
repo="$(cd "$(dirname "$0")/../../.." && pwd)"

if ! docker manifest inspect "$ARTI_IMAGE" >/dev/null 2>&1; then
    echo "not on Docker Hub: $ARTI_IMAGE" >&2
    exit 1
fi

MODAL_TOKEN_ID=$(go -C "$repo" run ./utility/secret/arti_secret MODAL_TOKEN_ID)
MODAL_TOKEN_SECRET=$(go -C "$repo" run ./utility/secret/arti_secret MODAL_TOKEN_SECRET)
export MODAL_TOKEN_ID MODAL_TOKEN_SECRET ARTI_IMAGE
[ -n "${ARTI_REGISTRY_SECRET:-}" ] && export ARTI_REGISTRY_SECRET
[ -n "${ARTI_MODAL_GPU:-}" ] && export ARTI_MODAL_GPU

exec modal deploy "$repo/cmd/dispatch/modal/arti_modal.py"
