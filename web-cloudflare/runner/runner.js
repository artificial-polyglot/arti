// runner.js - the arti run form at https://run.arti2.workers.dev
//
// The page itself (public/index.html, public/runner_client.js, validate.wasm) is served by the
// ASSETS binding; this Worker answers only /api/*.  The whole hostname is behind Cloudflare Zero
// Trust, which sets Cf-Access-Authenticated-User-Email on every request; the username comes from it.
//
// Routes:
//   GET    /api/me                   {email, username}
//   GET    /api/templates            ["QA.yaml", ...] from arti-models/templates/
//   GET    /api/templates/<name>     the template's YAML text
//   GET    /api/datasets             ["Magi N2MGUPNG", ...]: the top-level folders of arti-input
//   GET    /api/dataset?folder=<dir> [{key, size}]: every object in arti-input under <dir>/
//   GET    /api/input?key=<key>      a text file (.usx, .sfm, .usfm) in arti-input, for validation
//   GET    /api/folder?prefix=<dir>  {count}: objects already in arti-input under <dir>/
//   POST   /api/folder/delete        {prefix} deletes every object in arti-input under <prefix>/
//   PUT    /api/upload?key=<key>     the body becomes arti-input/<key>
//   POST   /api/submit               {platform: "runpod"|"runpod_pod"|"modal", yaml} starts the run:
//                                     {platform, id, logs}
//
// Secrets (wrangler secret put NAME -c runner.toml), never sent to the page:
//   RUNPOD_API_KEY  a RunPod key with job access to api.runpod.ai (no management rights needed)
//   RUNPOD_POD_KEY  a RunPod key with pods:write and serverless read, for runpod_pod
//   MODAL_KEY       a Modal proxy auth token's key (Modal-Key header)
//   MODAL_SECRET    the same token's secret (Modal-Secret header)

// The two places a run can go.  RunPod's endpoint image is set with
// cmd/dispatch/runpod/runpod_set_image.sh; Modal's with cmd/dispatch/modal/modal_deploy.sh, whose
// first deploy prints the submit URL to put here.
const RUNPOD_ENDPOINT = "gb0sb7j7fauouy";
const MODAL_SUBMIT_URL = "https://gary-griswold--arti-submit.us-east.modal.run";

// Where a run's log can be followed, shown on the page after a submit.  Modal's app page lists each
// call with its live log; RunPod's endpoint page lists requests by job id, with the workers' logs.
const RUNPOD_LOG_URL = `https://console.runpod.io/serverless/user/endpoint/${RUNPOD_ENDPOINT}`;
const MODAL_LOG_URL = "https://modal.com/apps/gary-griswold/main/deployed/arti";
const MODAL_LOG_COMMAND = "modal app logs arti";

// runpod_pod runs the job on a pod of its own, at the lower pod rate.  The pod takes its image,
// registry credential and environment (RunPod secret references) from the serverless endpoint, so
// runpod_set_image.sh sets the image for both.  Docker/handler.py sees ARTI_REQUEST_YAML, runs the
// one job and terminates the pod, with ARTI_POD_KEY: a RunPod secret holding a key with pods:write.
const RUNPOD_API = "https://api.runpod.io/v2";
const POD_GPU = "NVIDIA RTX PRO 6000 Blackwell Server Edition";
const POD_MIN_CUDA = "12.8"; // the image's torch is the cu128 build
const POD_DISK_GB = 128;
const POD_KEY_SECRET = "{{ RUNPOD_SECRET_ARTI_POD_KEY }}";
const POD_LOG_URL = "https://console.runpod.io/pods";

const APP_NAME = "/app/arti2";
const TIMEOUT_MINUTES = 1000; // RunPod's handler.py stops a run after 60 minutes unless told otherwise
const TEMPLATE_PREFIX = "templates/";

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (!url.pathname.startsWith("/api/")) {
      return env.ASSETS.fetch(request);
    }
    const email = userEmail(request, url);
    if (!email) {
      return json({ error: "not signed in (no Cloudflare Access identity)" }, 401);
    }
    try {
      return await route(request, env, url, email);
    } catch (err) {
      console.error(url.pathname, err);
      return json({ error: String(err && err.message ? err.message : err) }, 500);
    }
  },
};

async function route(request, env, url, email) {
  const path = url.pathname;
  const method = request.method;

  if (path === "/api/me" && method === "GET") {
    return json({ email, username: email.split("@")[0] });
  }

  if (path === "/api/templates" && method === "GET") {
    const names = [];
    let cursor;
    do {
      const page = await env.ARTI_MODELS.list({ prefix: TEMPLATE_PREFIX, cursor });
      for (const obj of page.objects) {
        const name = obj.key.slice(TEMPLATE_PREFIX.length);
        if (isTemplateName(name)) names.push(name);
      }
      cursor = page.truncated ? page.cursor : undefined;
    } while (cursor);
    names.sort((a, b) => a.localeCompare(b));
    return json(names);
  }

  if (path.startsWith("/api/templates/") && method === "GET") {
    const name = decodeURIComponent(path.slice("/api/templates/".length));
    if (!isTemplateName(name)) return json({ error: "bad template name" }, 400);
    const obj = await env.ARTI_MODELS.get(TEMPLATE_PREFIX + name);
    if (!obj) return json({ error: "no template " + name }, 404);
    return new Response(await obj.text(), { headers: { "content-type": "text/plain; charset=utf-8" } });
  }

  if (path === "/api/datasets" && method === "GET") {
    const folders = [];
    let cursor;
    do {
      const page = await env.ARTI_INPUT.list({ delimiter: "/", cursor });
      for (const p of page.delimitedPrefixes) folders.push(p.slice(0, -1));
      cursor = page.truncated ? page.cursor : undefined;
    } while (cursor);
    folders.sort((a, b) => a.localeCompare(b));
    return json(folders);
  }

  if (path === "/api/dataset" && method === "GET") {
    const prefix = folderPrefix(url.searchParams.get("folder"));
    if (!prefix) return json({ error: "bad folder name" }, 400);
    const files = [];
    let cursor;
    do {
      const page = await env.ARTI_INPUT.list({ prefix, cursor });
      for (const o of page.objects) files.push({ key: o.key, size: o.size });
      cursor = page.truncated ? page.cursor : undefined;
    } while (cursor);
    return json(files);
  }

  // Only text files are served, for validating a dataset already in arti-input.
  if (path === "/api/input" && method === "GET") {
    const key = url.searchParams.get("key") || "";
    if (!isObjectKey(key) || !/\.(usx|sfm|usfm)$/i.test(key)) return json({ error: "bad text file path" }, 400);
    const obj = await env.ARTI_INPUT.get(key);
    if (!obj) return json({ error: "no file " + key }, 404);
    return new Response(obj.body, { headers: { "content-type": "application/octet-stream" } });
  }

  if (path === "/api/folder" && method === "GET") {
    const prefix = folderPrefix(url.searchParams.get("prefix"));
    if (!prefix) return json({ error: "bad folder name" }, 400);
    let count = 0;
    let cursor;
    do {
      const page = await env.ARTI_INPUT.list({ prefix, cursor });
      count += page.objects.length;
      cursor = page.truncated ? page.cursor : undefined;
    } while (cursor);
    return json({ count });
  }

  if (path === "/api/folder/delete" && method === "POST") {
    const body = await request.json();
    const prefix = folderPrefix(body && body.prefix);
    if (!prefix) return json({ error: "bad folder name" }, 400);
    // List from the start each time: a cursor taken before a delete can skip objects after it.
    let deleted = 0;
    for (;;) {
      const page = await env.ARTI_INPUT.list({ prefix });
      const keys = page.objects.map((o) => o.key);
      if (keys.length === 0) break;
      await env.ARTI_INPUT.delete(keys); // a list page holds at most 1000, the delete limit
      deleted += keys.length;
    }
    console.log("deleted", deleted, "objects under arti-input/" + prefix, "for", email);
    return json({ deleted });
  }

  if (path === "/api/upload" && method === "PUT") {
    const key = url.searchParams.get("key") || "";
    if (!isObjectKey(key)) return json({ error: "bad file path" }, 400);
    if (!request.body) return json({ error: "empty upload" }, 400);
    const contentType = request.headers.get("content-type") || "application/octet-stream";
    const obj = await env.ARTI_INPUT.put(key, request.body, { httpMetadata: { contentType } });
    return json({ key, size: obj.size });
  }

  if (path === "/api/submit" && method === "POST") {
    const body = await request.json();
    const yaml = body && typeof body.yaml === "string" ? body.yaml : "";
    if (yaml.trim() === "") return json({ error: "the request is empty" }, 400);
    if (body.platform === "runpod") return submitRunPod(env, yaml, email);
    if (body.platform === "runpod_pod") return submitRunPodPod(env, yaml, email);
    if (body.platform === "modal") return submitModal(env, yaml, email);
    return json({ error: "unknown platform " + body.platform }, 400);
  }

  return json({ error: "not found" }, 404);
}

async function submitRunPod(env, yaml, email) {
  if (!env.RUNPOD_API_KEY) return json({ error: "RUNPOD_API_KEY is not set on the runner Worker" }, 500);
  const resp = await fetch(`https://api.runpod.ai/v2/${RUNPOD_ENDPOINT}/run`, {
    method: "POST",
    headers: { "content-type": "application/json", authorization: "Bearer " + env.RUNPOD_API_KEY },
    body: JSON.stringify({
      input: { request_yaml: yaml, appName: APP_NAME, timeout_minutes: TIMEOUT_MINUTES },
    }),
  });
  const text = await resp.text();
  if (!resp.ok) return json({ error: `RunPod refused the run (${resp.status}): ${text.slice(0, 500)}` }, 502);
  let id = "";
  try { id = JSON.parse(text).id || ""; } catch (e) { /* reported below */ }
  if (!id) return json({ error: "RunPod gave no job id: " + text.slice(0, 500) }, 502);
  console.log("submitted to RunPod", id, "for", email);
  return json({ platform: "runpod", id, logs: { url: RUNPOD_LOG_URL } });
}

async function submitRunPodPod(env, yaml, email) {
  if (!env.RUNPOD_POD_KEY) return json({ error: "RUNPOD_POD_KEY is not set on the runner Worker" }, 500);
  const auth = { authorization: "Bearer " + env.RUNPOD_POD_KEY };
  const epResp = await fetch(`${RUNPOD_API}/serverless/${RUNPOD_ENDPOINT}`, { headers: auth });
  const epText = await epResp.text();
  if (!epResp.ok) return json({ error: `RunPod did not give the endpoint's settings (${epResp.status}): ${epText.slice(0, 500)}` }, 502);
  const endpoint = JSON.parse(epText);
  if (!endpoint.image) return json({ error: "the RunPod endpoint has no image" }, 502);

  const pod = {
    name: "arti-" + email.split("@")[0] + "-" + new Date().toISOString().slice(0, 16).replace(/[-:T]/g, ""),
    image: endpoint.image,
    gpu: { id: POD_GPU, count: 1, minCudaVersion: POD_MIN_CUDA },
    disk: POD_DISK_GB,
    env: {
      ...(endpoint.env || {}),
      ARTI_POD_KEY: POD_KEY_SECRET,
      ARTI_REQUEST_YAML: yaml,
      ARTI_APP_NAME: APP_NAME,
      ARTI_TIMEOUT_MINUTES: String(TIMEOUT_MINUTES),
    },
  };
  if (endpoint.registry) pod.registry = endpoint.registry;
  const resp = await fetch(`${RUNPOD_API}/pods`, {
    method: "POST",
    headers: { "content-type": "application/json", ...auth },
    body: JSON.stringify(pod),
  });
  const text = await resp.text();
  if (!resp.ok) return json({ error: `RunPod did not create the pod (${resp.status}): ${text.slice(0, 500)}` }, 502);
  let id = "";
  try { id = JSON.parse(text).id || ""; } catch (e) { /* reported below */ }
  if (!id) {
    // 202: queued until a GPU is free; the pod's id is not known yet.
    if (resp.status === 202) return json({ platform: "runpod_pod", id: "queued", logs: { url: POD_LOG_URL } });
    return json({ error: "RunPod gave no pod id: " + text.slice(0, 500) }, 502);
  }
  console.log("started RunPod pod", id, "with", endpoint.image, "for", email);
  return json({ platform: "runpod_pod", id, logs: { url: POD_LOG_URL } });
}

async function submitModal(env, yaml, email) {
  if (!env.MODAL_KEY || !env.MODAL_SECRET) {
    return json({ error: "MODAL_KEY and MODAL_SECRET are not set on the runner Worker" }, 500);
  }
  if (MODAL_SUBMIT_URL.includes("WORKSPACE")) {
    return json({ error: "MODAL_SUBMIT_URL in runner.js has not been set" }, 500);
  }
  const resp = await fetch(MODAL_SUBMIT_URL, {
    method: "POST",
    headers: { "content-type": "application/json", "Modal-Key": env.MODAL_KEY, "Modal-Secret": env.MODAL_SECRET },
    body: JSON.stringify({ request_yaml: yaml, app_name: APP_NAME }),
  });
  const text = await resp.text();
  if (!resp.ok) return json({ error: `Modal refused the run (${resp.status}): ${text.slice(0, 500)}` }, 502);
  let result = {};
  try { result = JSON.parse(text); } catch (e) { /* reported below */ }
  if (!result.id) return json({ error: "Modal gave no call id: " + (result.error || text.slice(0, 500)) }, 502);
  console.log("submitted to Modal", result.id, "for", email);
  return json({ platform: "modal", id: result.id, logs: { url: MODAL_LOG_URL, command: MODAL_LOG_COMMAND } });
}

// userEmail is the Zero Trust identity.  wrangler dev on localhost has no Access in front of it,
// so there the user is dev@localhost.
function userEmail(request, url) {
  const email = request.headers.get("cf-access-authenticated-user-email");
  if (email) return email;
  if (url.hostname === "localhost" || url.hostname === "127.0.0.1") return "dev@localhost";
  return "";
}

function isTemplateName(name) {
  return /^[A-Za-z0-9][A-Za-z0-9_. -]*\.yaml$/.test(name);
}

// isObjectKey accepts a relative path with no empty, "." or ".." parts.
function isObjectKey(key) {
  if (key === "" || key.length > 1024 || key.startsWith("/")) return false;
  return key.split("/").every((part) => part !== "" && part !== "." && part !== "..");
}

// folderPrefix turns a dropped folder's name into the listing prefix "<name>/".
function folderPrefix(name) {
  if (typeof name !== "string" || !isObjectKey(name) || name.includes("/")) return "";
  return name + "/";
}

function json(value, status = 200) {
  return new Response(JSON.stringify(value), {
    status,
    headers: { "content-type": "application/json; charset=utf-8" },
  });
}
