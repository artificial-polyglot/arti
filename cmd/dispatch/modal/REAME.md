### Modal.com Service

# Comand to build Docker

Docker/runpod_arti/build_image.sh v0.1.147

# Command to run_modal.sh

ARTI_REGISTRY_SECRET=docker_account \
    ARTI_IMAGE=garyngriswold/runpod_arti:v0.1.xxx \
    cmd/dispatch/modal/run_modal.sh ~/arti2/request.yaml

# Running a Modal Commnd that requires API keys

cd "$GOPROJ" && MODAL_TOKEN_ID=$(go run ./utility/secret/arti_secret \
    MODAL_TOKEN_ID) MODAL_TOKEN_SECRET=$(go run ./utility/secret/arti_secret MODAL_TOKEN_SECRET) modal app list


# Command to install secrets in modal

cd "$GOPROJ" && s() { go run ./utility/secret/arti_secret "$1"; } && \
    modal secret create arti --force \
    S3_ACCESS_KEY_ID="$(s S3_ACCESS_KEY_ID)"
