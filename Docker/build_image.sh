#!/bin/bash
# Build the arti image, check it holds no secret files, and push it to Docker Hub.
# Used for both Modal and RunPod.  Then, with the same version, run cmd/dispatch/runpod/runpod_set_image.sh for RunPod and
# cmd/dispatch/modal/modal_deploy.sh for the runner web page's Modal runs.
#
#   Docker/build_image.sh v0.1.143
set -euo pipefail

if [ $# -ne 1 ]; then
    echo "usage: $0 version (e.g. v0.1.143)" >&2
    exit 1
fi
version="$1"
cd "$(dirname "$0")/.."

# The token is read before tracing starts, and notify turns tracing off, so it is never printed.
ntfy_token=$(go run ./utility/secret/arti_secret NTFY_API_TOKEN)
notify() {
    { set +x; } 2>/dev/null
    echo "notify: $1"
    curl -sS -d "$1" https://ntfy.sh/arti2 -H "Authorization: Bearer ${ntfy_token}" >/dev/null || true
    set -x
}
set -x

docker builder prune
docker build --platform linux/amd64 -f Docker/Dockerfile -t arti2 .

# Until .dockerignore was added (2026-11-20) every pushed image held README.secret and env.secret,
# with live keys, in a public repository.  Refuse to push if any such file is in the image.
set +x
found=$(docker run --rm --platform linux/amd64 --entrypoint find arti2 / \
    \( -path /proc -o -path /sys \) -prune -o \
    \( -name '*.secret' -o -name '*.secrets' -o -name '.env' -o -name '.env.*' \) -print 2>/dev/null || true)
if [ -n "$found" ]; then
    echo "not pushing: the image holds secret files:" >&2
    echo "$found" >&2
    notify "Build ${version} failed"
    exit 1
fi
echo "no secret files in the image"
set -x

docker login
docker tag arti2 garyngriswold/arti2:${version}
docker push garyngriswold/arti2:${version}

notify "Build ${version} finished"
