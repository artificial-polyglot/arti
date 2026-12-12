// runner.js - the arti run form, at each customer's run. hostname (cmd/article/SPEC.md 3.8, O6, O9)
//
// The page itself (public/index.html, public/runner_client.js, validate.wasm) is served by the
// ASSETS binding; this Worker answers only /api/*.  The hostname is behind Cloudflare Zero Trust,
// which sets Cf-Access-Authenticated-User-Email on every request; the username comes from it.
//
// Everything about the customer comes from the arti-config KV namespace (shared/config.js): the
// buckets, the platforms offered, the RunPod endpoint, the Modal environment and submit URL.  The
// buckets are reached through the S3 API (shared/storage.js).  Deploy with article workers deploy.
//
// Routes ("Input" and "Models" are the customer's input and models buckets):
//   GET    /api/me                   {email, username, platforms}
//   GET    /api/templates            ["QA.yaml", ...] from Models templates/
//   GET    /api/templates/<name>     the template's YAML text
//   GET    /api/datasets             ["Magi N2MGUPNG", ...]: the top-level folders of Input
//   GET    /api/dataset?folder=<dir> [{key, size}]: every object in Input under <dir>/
//   GET    /api/input?key=<key>      a text file (.usx, .sfm, .usfm) in Input, for validation
//   GET    /api/folder?prefix=<dir>  {count}: objects already in Input under <dir>/
//   POST   /api/folder/delete        {prefix} deletes every object in Input under <prefix>/
//   PUT    /api/upload?key=<key>     the body becomes Input/<key>
//   POST   /api/submit               {platform: "runpod"|"runpod_pod"|"modal", yaml} starts the run:
//                                     {platform, id, logs}
//
// Secrets (article secrets push run), never sent to the page:
//   RUNPOD_API_KEY       a RunPod key with job access to api.runpod.ai
//   RUNPOD_POD_KEY       a RunPod key with pods:write and serverless read, for runpod_pod
//   MODAL_PROXY_KEY      a Modal proxy auth token's key (Modal-Key header)
//   MODAL_PROXY_SECRET   the same token's secret (Modal-Secret header)
//   S3_ACCESS_KEY_ID, S3_SECRET_ACCESS_KEY   the operator's storage key

import { siteFor, s3Keys } from "../shared/config.js";
import { openBucket } from "../shared/storage.js";

const RUNPOD_API = "https://api.runpod.io/v2";
const RUNPOD_JOB_API = "https://api.runpod.ai/v2";
const POD_LOG_URL = "https://console.runpod.io/pods";
const TEMPLATE_PREFIX = "templates/";

// The page's platform names, and the names the customer record's platforms use.
const PLATFORMS = { runpod: "runpod", runpod_pod: "pod", modal: "modal" };

// The bucket words a request may use, and the job variable for each (SPEC.md 3.9, O6).
const BUCKET_WORDS = ["Input", "Output", "Models"];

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
      const site = await siteFor(request, env);
      if (!site) return json({ error: "not found" }, 404);
      return await route(request, env, url, email, site);
    } catch (err) {
      console.error(url.pathname, err);
      return json({ error: String(err && err.message ? err.message : err) }, 500);
    }
  },
};

async function route(request, env, url, email, site) {
  const path = url.pathname;
  const method = request.method;
  const { customer, operator } = site;
  const keys = s3Keys(env);
  const input = openBucket(operator.storage, keys, customer.buckets.input);
  const models = openBucket(operator.storage, keys, customer.buckets.models);

  if (path === "/api/me" && method === "GET") {
    const platforms = Object.keys(PLATFORMS).filter((p) => customer.platforms.includes(PLATFORMS[p]));
    return json({ email, username: email.split("@")[0], platforms });
  }

  if (path === "/api/templates" && method === "GET") {
    const names = [];
    let cursor;
    do {
      const page = await models.list({ prefix: TEMPLATE_PREFIX, cursor });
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
    const obj = await models.get(TEMPLATE_PREFIX + name);
    if (!obj) return json({ error: "no template " + name }, 404);
    return new Response(await obj.text(), { headers: { "content-type": "text/plain; charset=utf-8" } });
  }

  if (path === "/api/datasets" && method === "GET") {
    const folders = [];
    let cursor;
    do {
      const page = await input.list({ delimiter: "/", cursor });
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
      const page = await input.list({ prefix, cursor });
      for (const o of page.objects) files.push({ key: o.key, size: o.size });
      cursor = page.truncated ? page.cursor : undefined;
    } while (cursor);
    return json(files);
  }

  // Only text files are served, for validating a dataset already in Input.
  if (path === "/api/input" && method === "GET") {
    const key = url.searchParams.get("key") || "";
    if (!isObjectKey(key) || !/\.(usx|sfm|usfm)$/i.test(key)) return json({ error: "bad text file path" }, 400);
    const obj = await input.get(key);
    if (!obj) return json({ error: "no file " + key }, 404);
    return new Response(obj.body, { headers: { "content-type": "application/octet-stream" } });
  }

  if (path === "/api/folder" && method === "GET") {
    const prefix = folderPrefix(url.searchParams.get("prefix"));
    if (!prefix) return json({ error: "bad folder name" }, 400);
    let count = 0;
    let cursor;
    do {
      const page = await input.list({ prefix, cursor });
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
      const page = await input.list({ prefix });
      const keys = page.objects.map((o) => o.key);
      if (keys.length === 0) break;
      await input.delete(keys); // a list page holds at most 1000, the delete limit
      deleted += keys.length;
    }
    console.log("deleted", deleted, "objects under Input/" + prefix, "for", email);
    return json({ deleted });
  }

  if (path === "/api/upload" && method === "PUT") {
    const key = url.searchParams.get("key") || "";
    if (!isObjectKey(key)) return json({ error: "bad file path" }, 400);
    if (!request.body) return json({ error: "empty upload" }, 400);
    // S3 needs the length of a streamed body; a FixedLengthStream gives the request its length.
    const size = Number(request.headers.get("content-length"));
    if (!Number.isSafeInteger(size) || size < 0) return json({ error: "the upload has no Content-Length" }, 411);
    const contentType = request.headers.get("content-type") || "application/octet-stream";
    const { readable, writable } = new FixedLengthStream(size);
    await Promise.all([request.body.pipeTo(writable), input.put(key, readable, { httpMetadata: { contentType } })]);
    return json({ key, size });
  }

  if (path === "/api/submit" && method === "POST") {
    const body = await request.json();
    const yaml = body && typeof body.yaml === "string" ? body.yaml : "";
    if (yaml.trim() === "") return json({ error: "the request is empty" }, 400);
    const platform = body.platform;
    if (!Object.hasOwn(PLATFORMS, platform)) return json({ error: "unknown platform " + platform }, 400);
    if (!customer.platforms.includes(PLATFORMS[platform])) return json({ error: platform + " is not offered here" }, 400);
    const refused = realBuckets(yaml);
    if (refused.length > 0) {
      return json({ error: "a request names buckets only as s3://Input/, s3://Output/ or s3://Models/, not " +
        refused.map((b) => "s3://" + b + "/").join(", ") }, 400);
    }
    const job = { site, yaml, email, settings: jobSettings(customer) };
    if (platform === "runpod") return submitRunPod(env, job);
    if (platform === "runpod_pod") return submitRunPodPod(env, job);
    return submitModal(env, job);
  }

  return json({ error: "not found" }, 404);
}

// realBuckets lists the buckets a request names other than the bucket words.  arti makes the same
// check when it reads the request; this one reports it before the run starts.
export function realBuckets(yaml) {
  const found = new Set();
  for (const [, bucket] of yaml.matchAll(/s3:\/\/([^\/\s'"]*)/g)) {
    if (!BUCKET_WORDS.includes(bucket)) found.add(bucket);
  }
  return [...found];
}

// jobSettings are the job's bucket names, from the customer record, whatever the request says.
export function jobSettings(customer) {
  return {
    FCBH_DATASET_IN_BUCKET: customer.buckets.input,
    FCBH_DATASET_IO_BUCKET: customer.buckets.output,
    FCBH_MODELS_BUCKET: customer.buckets.models,
  };
}

async function submitRunPod(env, { site, yaml, email, settings }) {
  if (!env.RUNPOD_API_KEY) return json({ error: "RUNPOD_API_KEY is not set on the run Worker" }, 500);
  const { customer, operator } = site;
  const endpoint = customer.runpod.endpoint;
  const resp = await fetch(`${RUNPOD_JOB_API}/${endpoint}/run`, {
    method: "POST",
    headers: { "content-type": "application/json", authorization: "Bearer " + env.RUNPOD_API_KEY },
    body: JSON.stringify({
      input: { request_yaml: yaml, appName: operator.job.app_name, timeout_minutes: operator.job.timeout_minutes, settings },
    }),
  });
  const text = await resp.text();
  if (!resp.ok) return json({ error: `RunPod refused the run (${resp.status}): ${text.slice(0, 500)}` }, 502);
  let id = "";
  try { id = JSON.parse(text).id || ""; } catch (e) { /* reported below */ }
  if (!id) return json({ error: "RunPod gave no job id: " + text.slice(0, 500) }, 502);
  console.log("submitted to RunPod", id, "for", customer.customer, email);
  return json({ platform: "runpod", id, logs: { url: `https://console.runpod.io/serverless/user/endpoint/${endpoint}` } });
}

// A pod runs the job at the lower pod rate.  It takes its image, registry credential and
// environment (RunPod secret references) from the customer's serverless endpoint, which image set
// writes; a pod has no job input, so the bucket names go in its environment (SPEC.md 3.11).
// Docker/handler.py sees ARTI_REQUEST_YAML, runs the one job and terminates the pod.
async function submitRunPodPod(env, { site, yaml, email, settings }) {
  if (!env.RUNPOD_POD_KEY) return json({ error: "RUNPOD_POD_KEY is not set on the run Worker" }, 500);
  const { customer, operator } = site;
  const auth = { authorization: "Bearer " + env.RUNPOD_POD_KEY };
  const epResp = await fetch(`${RUNPOD_API}/serverless/${customer.runpod.endpoint}`, { headers: auth });
  const epText = await epResp.text();
  if (!epResp.ok) return json({ error: `RunPod did not give the endpoint's settings (${epResp.status}): ${epText.slice(0, 500)}` }, 502);
  const endpoint = JSON.parse(epText);
  if (!endpoint.image) return json({ error: "the RunPod endpoint has no image" }, 502);

  const user = email.split("@")[0].replace(/[^A-Za-z0-9_.-]/g, "");
  const pod = {
    name: `arti-${customer.customer}-${user}-` + new Date().toISOString().slice(0, 16).replace(/[-:T]/g, ""),
    image: endpoint.image,
    gpu: { id: operator.pod.gpu, count: 1, minCudaVersion: operator.pod.min_cuda },
    disk: operator.pod.disk_gb,
    env: {
      ...(endpoint.env || {}),
      ...settings,
      ARTI_REQUEST_YAML: yaml,
      ARTI_APP_NAME: operator.job.app_name,
      ARTI_TIMEOUT_MINUTES: String(operator.job.timeout_minutes),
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
  console.log("started RunPod pod", id, "with", endpoint.image, "for", customer.customer, email);
  return json({ platform: "runpod_pod", id, logs: { url: POD_LOG_URL } });
}

async function submitModal(env, { site, yaml, email, settings }) {
  if (!env.MODAL_PROXY_KEY || !env.MODAL_PROXY_SECRET) {
    return json({ error: "MODAL_PROXY_KEY and MODAL_PROXY_SECRET are not set on the run Worker" }, 500);
  }
  const { customer, operator } = site;
  if (!customer.modal.submit_url) return json({ error: "modal.submit_url is not set for " + customer.customer }, 500);
  const resp = await fetch(customer.modal.submit_url, {
    method: "POST",
    headers: { "content-type": "application/json", "Modal-Key": env.MODAL_PROXY_KEY, "Modal-Secret": env.MODAL_PROXY_SECRET },
    body: JSON.stringify({ request_yaml: yaml, app_name: operator.job.app_name, settings }),
  });
  const text = await resp.text();
  if (!resp.ok) return json({ error: `Modal refused the run (${resp.status}): ${text.slice(0, 500)}` }, 502);
  let result = {};
  try { result = JSON.parse(text); } catch (e) { /* reported below */ }
  if (!result.id) return json({ error: "Modal gave no call id: " + (result.error || text.slice(0, 500)) }, 502);
  console.log("submitted to Modal", result.id, "for", customer.customer, email);
  const environment = customer.modal.environment;
  return json({
    platform: "modal",
    id: result.id,
    logs: {
      url: `https://modal.com/apps/${operator.modal.workspace}/${environment}/deployed/arti`,
      command: `modal app logs arti --env ${environment}`,
    },
  });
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
