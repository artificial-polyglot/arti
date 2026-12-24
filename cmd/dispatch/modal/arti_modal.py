"""Run an arti request on Modal, using the same Docker image as RunPod.

The image's /app/arti2 binary does the work, exactly as RunPod's handler.py runs it; this
file only tells Modal which image, GPU, CPU and memory to use and hands the binary the request.

The run page (web-cloudflare/runner) starts runs through submit, a web endpoint of the deployed
app, passing the customer's buckets as settings.  `article image set` deploys this file into
each customer's Modal environment with that customer's image tag, and writes the Modal secrets
below (cmd/article/SPEC.md 3.6, O5).  A deployed app keeps the image it was deployed with, so
deploying again is how a new tag reaches the customer's runs.

Settings, read from the environment when the app is deployed (image set passes them):

    ARTI_IMAGE            Docker image to run (required), e.g. garyngriswold/arti2:v0.1.164
    ARTI_MODAL_GPU        Modal GPU type (default RTX-PRO-6000, the full 96 GB card)
    ARTI_REGISTRY_SECRET  name of a Modal secret holding the Docker Hub login, needed only while
                          the repository is private (unset: the image is pulled without a login)

Modal secrets, in each customer's environment:

    arti            S3_ACCESS_KEY_ID, S3_SECRET_ACCESS_KEY, S3_ENDPOINT_URL, S3_REGION,
                    NTFY_API_TOKEN, SMTP_USERNAME, SMTP_PASSWORD, SMTP_SENDER_EMAIL,
                    SMTP_HOST_NAME, SMTP_HOST_PORT and the customer's FCBH_DBP_KEY
    docker_account  REGISTRY_USERNAME and REGISTRY_PASSWORD, a Docker Hub read-only access token
"""

import os
import shutil
import subprocess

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
    else modal.Image.debian_slim()  # never deployed: image set always sets ARTI_IMAGE
)


# A job's settings may set only the job's buckets (cmd/article/SPEC.md 3.10), as in RunPod's
# Docker/handler.py, so a job's input can't change anything else about the container.
BUCKET_SETTINGS = ("FCBH_DATASET_IN_BUCKET", "FCBH_DATASET_IO_BUCKET", "FCBH_MODELS_BUCKET")


def job_env(settings):
    """The environment for the program: the container's, with the job's bucket settings.
    The image sets no buckets, so a job must bring all three: in its settings (serverless and
    Modal), or already in the container's environment (a pod).  Otherwise it is refused now,
    not part way through the run."""
    env = dict(os.environ)
    if settings is not None:
        if not isinstance(settings, dict):
            raise ValueError("settings must be an object")
        for name, value in settings.items():
            if name not in BUCKET_SETTINGS:
                raise ValueError(f"settings may not set {name}; only {', '.join(BUCKET_SETTINGS)}")
            if not isinstance(value, str) or value == "":
                raise ValueError(f"settings.{name} must be a bucket name")
            env[name] = value
    missing = [name for name in BUCKET_SETTINGS if not env.get(name)]
    if missing:
        raise ValueError(f"the job has no buckets ({', '.join(missing)}); submit it from the run page")
    return env


# Every run starts and ends with an empty data folder (FCBH_DATASET_DB: the run's audio, text,
# databases, downloaded adapters and temporary files) and no log file, so nothing of one run is
# left on a machine that RunPod or Modal may reuse for another job or give to someone else.  A
# serverless worker otherwise keeps its disk until it is scaled down.  The cost is that a dataset
# run again is downloaded again.  The image puts nothing of its own in the data folder.
def clean_workspace():
    data = os.environ.get("FCBH_DATASET_DB", "")
    removed = 0
    if data and os.path.isabs(data) and len(os.path.realpath(data).strip("/").split("/")) >= 2 \
            and os.path.isdir(data):
        for name in os.listdir(data):
            path = os.path.join(data, name)
            try:
                if os.path.isdir(path) and not os.path.islink(path):
                    shutil.rmtree(path)
                else:
                    os.remove(path)
                removed += 1
            except OSError as err:
                print("could not remove", path + ":", err, flush=True)
    elif data:
        print("not cleaning FCBH_DATASET_DB", repr(data), "(not a folder at least two levels deep)", flush=True)
    for name in ("FCBH_DATASET_FILES", "FCBH_DATASET_TMP"):
        if os.environ.get(name):
            os.makedirs(os.environ[name], exist_ok=True)
    log = os.environ.get("FCBH_DATASET_LOG_FILE", "")
    if log and os.path.isfile(log):
        try:
            os.remove(log)
        except OSError as err:
            print("could not remove", log + ":", err, flush=True)
    print("cleaned", data or "(no FCBH_DATASET_DB)", "-", removed, "entries removed", flush=True)


@app.function(
    image=image,
    gpu=GPU,
    cpu=CPU,
    memory=MEMORY,
    timeout=TIMEOUT,
    secrets=[modal.Secret.from_name("arti")],
)
def run(request_yaml: str, app_name: str = "/app/arti2", settings: dict = None) -> dict:
    # Like RunPod's handler.py: the data folder is emptied before and after the run, the binary's
    # stdout is returned, its stderr (the log) goes to
    # Modal's log, and completion is reported by the request's own notify_ok / notify_err.
    try:
        env = job_env(settings)
    except ValueError as err:
        return {"error": str(err)}
    call_id = modal.current_function_call_id()
    if call_id:
        env["ARTI_JOB_ID"] = call_id  # the id the run page showed, which arti logs
    clean_workspace()
    try:
        result = subprocess.run([app_name, request_yaml], stdout=subprocess.PIPE, stderr=None, text=True, env=env)
    finally:
        clean_workspace()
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
