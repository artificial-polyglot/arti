import json
import os
import shutil
import subprocess
import time
import urllib.request
import runpod

DEFAULT_TIMEOUT = 60

# A job's settings may set only the job's buckets (cmd/article/SPEC.md 3.10), so a job's input
# can't change anything else about the container.  Secrets never travel in a job's input.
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

def handler(job):
    job_input = job["input"]
    request_text = job_input["request_yaml"]
    appToRun = job_input.get("appName", "/app/arti2")
    timeout = job_input.get("timeout_minutes", DEFAULT_TIMEOUT)
    timeout *= 60  # convert to seconds
    try:
        env = job_env(job_input.get("settings"))
    except ValueError as err:
        return {"error": str(err)}
    if job.get("id"):
        env["ARTI_JOB_ID"] = job["id"]  # the serverless job id, which arti logs (a pod logs RUNPOD_POD_ID)

    clean_workspace()
    try:
        result = subprocess.run(
            [appToRun, request_text],
            stdout=subprocess.PIPE,
            stderr=None,
            text=True,
            timeout=timeout,
            env=env,
        )
    except subprocess.TimeoutExpired:
        return {"error": f"process timed out after {timeout} seconds"}
    finally:
        clean_workspace()

    stdout = (result.stdout or "").strip()
    if result.returncode != 0:
        return {
            "error": "process failed",
            "returncode": result.returncode,
            "stdout": stdout,
        }
    return {"status": "complete", "output": stdout}

# A RunPod pod runs one job and then removes itself.  The runner (web-cloudflare/runner/runner.js)
# creates the pod with the request in ARTI_REQUEST_YAML, so its presence means pod mode; a pod has
# no job input, so the bucket variables are in its environment already (SPEC 3.11).  Without it
# this is a serverless worker taking jobs from the endpoint's queue.  A pod that only stopped would
# keep its disk and could be restarted, and a container that simply exited would be restarted by
# RunPod and run the job again, so the pod is terminated, and if that fails it waits instead.
POD_API = "https://api.runpod.io/v2/pods/"

def run_pod_job():
    job = {"input": {
        "request_yaml": os.environ["ARTI_REQUEST_YAML"],
        "appName": os.environ.get("ARTI_APP_NAME", "/app/arti2"),
        "timeout_minutes": int(os.environ.get("ARTI_TIMEOUT_MINUTES", DEFAULT_TIMEOUT)),
    }}
    try:
        result = handler(job)
    except Exception as err:
        result = {"error": "handler failed: " + repr(err)}
    print("arti pod job:", json.dumps(result), flush=True)
    terminate_pod()

def terminate_pod():
    pod_id = os.environ.get("RUNPOD_POD_ID", "")
    # RUNPOD_API_KEY is the pod-scoped key RunPod sets in every pod; it may terminate its own pod.
    key = os.environ.get("RUNPOD_API_KEY", "")
    terminated = False
    if pod_id and key:
        req = urllib.request.Request(POD_API + pod_id, method="DELETE",
                                     headers={"Authorization": "Bearer " + key})
        try:
            with urllib.request.urlopen(req, timeout=60) as resp:
                print("terminating pod", pod_id, "status", resp.status, flush=True)
                terminated = True
        except Exception as err:
            print("could not terminate pod", pod_id + ":", err, flush=True)
    if not terminated:
        print("the pod was not terminated; terminate", pod_id or "it", "in the RunPod console", flush=True)
    # Wait for the termination (or for someone to do it) rather than exit and be restarted.
    while True:
        time.sleep(3600)

if __name__ == "__main__":
    if os.environ.get("ARTI_REQUEST_YAML"):
        run_pod_job()
    else:
        runpod.serverless.start({"handler": handler})


