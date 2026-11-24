import json
import os
import sys
import time
import subprocess
import requests
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]


def secret(name):
    # The Go code's lookup (utility/secret): the environment, else the Mac's Keychain.
    result = subprocess.run(["go", "run", "./utility/secret/arti_secret", name],
                            cwd=REPO, capture_output=True, text=True)
    if result.returncode != 0:
        print(result.stderr, end="", file=sys.stderr)
        sys.exit(1)
    return result.stdout.strip()


def notify(message):
    requests.post(
        "https://ntfy.sh/arti2",
        data=message.encode("utf-8"),
        headers = {"Authorization": f"Bearer {secret('NTFY_API_TOKEN')}"}
)

def main():
    if len(sys.argv) < 3:
        print("usage: build_request.py <app-name> <path-to-request.yaml>", file=sys.stderr)
        sys.exit(1)
    app_name = sys.argv[1]
    yaml_path = sys.argv[2]
    yaml_file = Path(yaml_path).name
    if len(sys.argv) == 4:
        run_local = False
    else:
        run_local = True

    # Read the YAML file's contents as a string
    try:
        with open(yaml_path, "r") as f:
            yaml_text = f.read()
    except OSError as e:
        print(f"cannot read {yaml_path}: {e}", file=sys.stderr)
        sys.exit(1)

    # Build the structure the handler expects
    payload = {
        "input": {
            "request_yaml": yaml_text,
            "appName": app_name,
            "timeout_minutes": 1000
        }
    }

    if run_local:
        out_path = os.path.join(os.path.dirname(yaml_path), "test_input.json")
        with open(out_path, "w") as f:
            json.dump(payload, f, indent=2)
        print(f"wrote {out_path}")

    else:
        endpoint = "fzfyyzux8a5dhi"
        api_key = secret("RUNNING_PHESANT")

        url = f"https://api.runpod.ai/v2/{endpoint}/run"
        headers = {
            "Content-Type": "application/json",
            "Authorization": api_key,
        }
        response = requests.post(url, headers=headers, json=payload)
        if not response.ok:
            print(f"RunPod returned {response.status_code}: {response.text}", file=sys.stderr)
        response.raise_for_status()
        print(response.json())
        job = response.json()
        job_id = job["id"]
        print(f"submitted job {job_id}")
        notify(f"Task {yaml_file} submitted job: {job_id}")
        #requests.post("https://ntfy.sh/arti2", data=f"Job {job_id} submitted: {yaml_path}")

        # Poll for completion
        status_url = f"https://api.runpod.ai/v2/{endpoint}/status/{job_id}"
        while True:
            time.sleep(30)
            status_response = requests.get(status_url, headers=headers)
            status_response.raise_for_status()
            status = status_response.json()
            print(status["status"])
            if status["status"] in ("COMPLETED", "FAILED"):
                break

        print(status)
        #requests.post("https://ntfy.sh/arti2", data=f"Job {job_id} finished: {status['status']}")
        notify(f"Task {yaml_file} finished: {status['status']}")

if __name__ == "__main__":
    main()