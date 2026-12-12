"""Run an arti request on Modal, using the same Docker image as RunPod.

The image's /app/arti2 binary does the work, exactly as RunPod's handler.py runs it; this
file only tells Modal which image, GPU, CPU and memory to use and hands the binary the request.
Start a run with run_modal.sh (next to this file), which supplies the Modal token from the
Keychain:

    cmd/dispatch/modal/run_modal.sh ~/arti2/P2LBEBTI_modal.yaml

The runner web page (web-cloudflare/runner) starts runs through submit, a web endpoint of the
deployed app.  Deploy it with modal_deploy.sh, giving the image tag: a deployed app keeps the image
it was deployed with, so deploying again is how a new build reaches the web page's runs.

    cmd/dispatch/modal/modal_deploy.sh v0.1.152

Settings, read from the environment when the run starts or the app is deployed (run_modal.sh and
modal_deploy.sh pass them through):

    ARTI_IMAGE            Docker image to run (required), e.g. garyngriswold/arti2:v0.1.143
    ARTI_MODAL_GPU        Modal GPU type (default RTX-PRO-6000, the full 96 GB card)
    ARTI_REGISTRY_SECRET  name of a Modal secret holding the Docker Hub login, needed only once
                          the repository is private (unset: the image is pulled without a login)

Modal secrets, created once (modal secret create, or the dashboard's Secrets page):

    arti       the variables RunPod's console sets for the container: S3_ACCESS_KEY_ID,
               S3_SECRET_ACCESS_KEY, S3_ENDPOINT_URL, S3_REGION, NTFY_API_TOKEN, SMTP_PASSWORD,
               SMTP_SENDER_EMAIL, SMTP_HOST_NAME, SMTP_HOST_PORT, FCBH_DBP_KEY
    docker_account  (private repository only) REGISTRY_USERNAME and REGISTRY_PASSWORD, a Docker Hub
               read-only access token; then set ARTI_REGISTRY_SECRET=docker_account
"""

import os
import subprocess
from pathlib import Path

import modal

IMAGE = os.environ.get("ARTI_IMAGE", "")
GPU = os.environ.get("ARTI_MODAL_GPU", "RTX-PRO-6000")
REGISTRY_SECRET = os.environ.get("ARTI_REGISTRY_SECRET", "")

# 8 physical cores is RunPod's 16 vCPU.  Memory is (request, limit) in MiB: Modal bills the larger
# of the request and what is used, so 32 GiB is paid for and the run may grow to 96 GiB (RunPod's
# 94 GB) rather than be killed.  Modal's dashboard shows the peak, which sets the request next time.
CPU = 8.0
MEMORY = (32 * 1024, 96 * 1024)
TIMEOUT = 24 * 60 * 60  # Modal's maximum; a full 32-epoch run took about 3 hours on RunPod

app = modal.App("arti")

image = (
    modal.Image.from_registry(
        IMAGE, secret=modal.Secret.from_name(REGISTRY_SECRET) if REGISTRY_SECRET else None
    )
    if IMAGE
    else modal.Image.debian_slim()  # never run: main() stops first when ARTI_IMAGE is not set
)


# A job's settings may set only the job's buckets (cmd/article/SPEC.md 3.10), as in RunPod's
# Docker/handler.py, so a job's input can't change anything else about the container.
BUCKET_SETTINGS = ("FCBH_DATASET_IN_BUCKET", "FCBH_DATASET_IO_BUCKET", "FCBH_MODELS_BUCKET")


def job_env(settings):
    """The environment for the program: the container's, with the job's bucket settings.
    A job without settings keeps the buckets the Dockerfile sets (until stage 5)."""
    env = dict(os.environ)
    if settings is None:
        return env
    if not isinstance(settings, dict):
        raise ValueError("settings must be an object")
    for name, value in settings.items():
        if name not in BUCKET_SETTINGS:
            raise ValueError(f"settings may not set {name}; only {', '.join(BUCKET_SETTINGS)}")
        if not isinstance(value, str) or value == "":
            raise ValueError(f"settings.{name} must be a bucket name")
        env[name] = value
    return env


@app.function(
    image=image,
    gpu=GPU,
    cpu=CPU,
    memory=MEMORY,
    timeout=TIMEOUT,
    secrets=[modal.Secret.from_name("arti")],
)
def run(request_yaml: str, app_name: str = "/app/arti2", settings: dict = None) -> dict:
    # Like RunPod's handler.py: the binary's stdout is returned, its stderr (the log) goes to
    # Modal's log, and completion is reported by the request's own notify_ok / notify_err.
    try:
        env = job_env(settings)
    except ValueError as err:
        return {"error": str(err)}
    result = subprocess.run([app_name, request_yaml], stdout=subprocess.PIPE, stderr=None, text=True, env=env)
    stdout = (result.stdout or "").strip()
    if result.returncode != 0:
        return {"error": "process failed", "returncode": result.returncode, "stdout": stdout}
    return {"status": "complete", "output": stdout}


# The web page's entry point: a small container that only spawns run and returns its call id, so
# the request does not wait for the run.  requires_proxy_auth: Modal rejects any request without a
# proxy auth token (headers Modal-Key and Modal-Secret), which the runner Worker holds as secrets.
web_image = modal.Image.debian_slim().pip_install("fastapi[standard]")


@app.function(image=web_image)
@modal.fastapi_endpoint(method="POST", requires_proxy_auth=True)
def submit(body: dict) -> dict:
    request_yaml = body.get("request_yaml", "")
    if not isinstance(request_yaml, str) or request_yaml.strip() == "":
        return {"error": "request_yaml is missing"}
    settings = body.get("settings")
    try:
        job_env(settings)  # refuse bad settings now, not in the run's log
    except ValueError as err:
        return {"error": str(err)}
    call = run.spawn(request_yaml, body.get("app_name", "/app/arti2"), settings)
    return {"id": call.object_id}


@app.local_entrypoint()
def main(yaml: str, app_name: str = "/app/arti2"):
    if not IMAGE:
        raise SystemExit("ARTI_IMAGE is not set, e.g. ARTI_IMAGE=garyngriswold/arti2:v0.1.143")
    request_yaml = Path(yaml).expanduser().read_text()
    print(f"running {Path(yaml).name} on Modal: {IMAGE}, {GPU}, {CPU:g} cores, memory {MEMORY} MiB")
    # spawn, not remote: a remote call is cancelled if this local process stops or loses its
    # connection (the Mac sleeping, a network change), which cancelled two N2MGUPNG runs.  A spawned
    # call in a detached app runs to the end on its own; get() only waits for its output.
    call = run.spawn(request_yaml, app_name)
    print(call.get())
