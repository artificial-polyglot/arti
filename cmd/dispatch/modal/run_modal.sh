#!/bin/bash
# Run an arti request on Modal.  See arti_modal.py for the settings and the Modal secrets it needs.
#
#   ARTI_IMAGE=garyngriswold/runpod_arti:v0.1.143 cmd/dispatch/modal/run_modal.sh ~/arti2/P2LBEBTI_modal.yaml
#
# The Modal token comes from utility/secret (the Keychain), not ~/.modal.toml, so no plain-text copy
# is kept.  Make a token in the Modal dashboard (Settings, API Tokens) and add both halves:
#   security add-generic-password -a "$USER" -s MODAL_TOKEN_ID -w
#   security add-generic-password -a "$USER" -s MODAL_TOKEN_SECRET -w
# The modal command comes from: pip install modal (into any Python environment on the PATH).
#
# --detach keeps the run going on Modal if this terminal is closed or the Mac sleeps.
set -euo pipefail

if [ $# -ne 1 ]; then
    echo "usage: ARTI_IMAGE=image:tag $0 request.yaml" >&2
    exit 1
fi
: "${ARTI_IMAGE:?set ARTI_IMAGE, e.g. garyngriswold/runpod_arti:v0.1.143}"
yaml="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
repo="$(cd "$(dirname "$0")/../../.." && pwd)"

MODAL_TOKEN_ID=$(go -C "$repo" run ./utility/secret/arti_secret MODAL_TOKEN_ID)
MODAL_TOKEN_SECRET=$(go -C "$repo" run ./utility/secret/arti_secret MODAL_TOKEN_SECRET)
export MODAL_TOKEN_ID MODAL_TOKEN_SECRET ARTI_IMAGE
[ -n "${ARTI_REGISTRY_SECRET:-}" ] && export ARTI_REGISTRY_SECRET
[ -n "${ARTI_MODAL_GPU:-}" ] && export ARTI_MODAL_GPU

exec modal run --detach "$repo/cmd/dispatch/modal/arti_modal.py" --yaml "$yaml"
