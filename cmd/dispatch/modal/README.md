### Modal.com Service

`arti_modal.py` is the Modal app `arti`.  `article image set` deploys it into each customer's
Modal environment, and the run page submits jobs to its `submit` web endpoint
(cmd/article/SPEC.md 3.6 and O5).  Jobs are no longer started from the command line.

# Running a Modal command that requires API keys

cd "$GOPROJ" && MODAL_TOKEN_ID=$(go run ./utility/secret/arti_secret \
    MODAL_TOKEN_ID) MODAL_TOKEN_SECRET=$(go run ./utility/secret/arti_secret MODAL_TOKEN_SECRET) modal app list

# Logs of the deployed app

modal app logs arti --env main --since 6h --timestamps
