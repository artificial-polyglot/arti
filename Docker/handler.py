import json
import os
import subprocess
import time
import urllib.request
import runpod

DEFAULT_TIMEOUT = 60

def handler(job):
    job_input = job["input"]
    request_text = job_input["request_yaml"]
    appToRun = job_input.get("appName", "/app/arti2")
    timeout = job_input.get("timeout_minutes", DEFAULT_TIMEOUT)
    timeout *= 60  # convert to seconds

    try:
        result = subprocess.run(
            [appToRun, request_text],
            stdout=subprocess.PIPE,
            stderr=None,
            text=True,
            timeout=timeout,
        )
    except subprocess.TimeoutExpired:
        return {"error": f"process timed out after {timeout} seconds"}

    stdout = (result.stdout or "").strip()
    if result.returncode != 0:
        return {
            "error": "process failed",
            "returncode": result.returncode,
            "stdout": stdout,
        }
    return {"status": "complete", "output": stdout}

# A RunPod pod runs one job and then removes itself.  The runner (web-cloudflare/runner/runner.js)
# creates the pod with the request in ARTI_REQUEST_YAML, so its presence means pod mode; without it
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
    # ARTI_POD_KEY is a RunPod key with pods:write, from a RunPod secret; RUNPOD_API_KEY is the
    # pod-scoped key RunPod sets in every pod, tried in case it may terminate its own pod.
    keys = [(name, os.environ.get(name, "")) for name in ("ARTI_POD_KEY", "RUNPOD_API_KEY")]
    for name, key in keys:
        if not pod_id or not key:
            continue
        req = urllib.request.Request(POD_API + pod_id, method="DELETE",
                                     headers={"Authorization": "Bearer " + key})
        try:
            with urllib.request.urlopen(req, timeout=60) as resp:
                print("terminating pod", pod_id, "with", name, "status", resp.status, flush=True)
                break
        except Exception as err:
            print("could not terminate pod", pod_id, "with", name + ":", err, flush=True)
    else:
        print("the pod was not terminated; terminate", pod_id or "it", "in the RunPod console", flush=True)
    # Wait for the termination (or for someone to do it) rather than exit and be restarted.
    while True:
        time.sleep(3600)

if __name__ == "__main__":
    if os.environ.get("ARTI_REQUEST_YAML"):
        run_pod_job()
    else:
        runpod.serverless.start({"handler": handler})


