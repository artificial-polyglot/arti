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
//   GET    /api/models?base=<b>      ["N2SKNBSP", ...]: the datasets with a trained <b> model in
//                                     Models (training2.model_base, as facebook/mms-1b)
//   GET    /api/datasets             ["Magi N2MGUPNG", ...]: the top-level folders of Input
//   GET    /api/dataset?folder=<dir> [{key, size}]: every object in Input under <dir>/
//   GET    /api/input?key=<key>      a text file (.usx, .sfm, .usfm) in Input, for validation
//   GET    /api/folder?prefix=<dir>  {count}: objects already in Input under <dir>/
//   POST   /api/folder/delete        {prefix} deletes every object in Input under <prefix>/
//   POST   /api/upload-urls          {keys: [...]} -> [{key, url}]: presigned PUT URLs, valid for an
//                                     hour, with which the page uploads each file straight to Input
//                                     (the bucket's CORS rule must allow this page's origin)
//   POST   /api/submit               {yaml} starts the run on the platform its run.platform names
//                                     ("runpod", "runpod_pod" or "modal", from the template):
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
const UPLOAD_URLS_MAX = 1000; // presigned upload URLs per request
const UPLOAD_URL_SECONDS = 3600; // how long the page has to start each upload

// The page's platform names, and the names the customer record's platforms use.
const PLATFORMS = { runpod: "runpod", runpod_pod: "pod", modal: "modal" };

// The bucket words a request may use, and the job variable for each (SPEC.md 3.9, O6).
const BUCKET_WORDS = ["Input", "Output", "Models"];

// The first build whose arti reads a request's run section (SPEC.md 3.13).  Older builds decode
// requests strictly and would refuse it, so it is added only for this tag or later.
const RUN_SECTION_FROM = "v0.1.166";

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

  // The dataset folders under the model base's folder, for the Use model list.  The 3-letter
  // folders are older models kept by language, which are not named by a dataset.
  if (path === "/api/models" && method === "GET") {
    const base = url.searchParams.get("base") || "";
    if (!/^[A-Za-z0-9._-]+(\/[A-Za-z0-9._-]+)?$/.test(base)) return json({ error: "bad model base" }, 400);
    const prefix = base.replaceAll("/", "-") + "/";
    const names = [];
    let cursor;
    do {
      const page = await models.list({ prefix, delimiter: "/", cursor });
      for (const p of page.delimitedPrefixes) {
        const name = p.slice(prefix.length, -1);
        if (!/^[a-z]{3}$/.test(name)) names.push(name);
      }
      cursor = page.truncated ? page.cursor : undefined;
    } while (cursor);
    names.sort((a, b) => a.localeCompare(b));
    return json(names);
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

  // The page uploads each file straight to the bucket, so no file passes through the Worker (whose
  // request body limit is 100 MB on the free plan) and the upload goes at R2's speed.
  if (path === "/api/upload-urls" && method === "POST") {
    const body = await request.json();
    const keys = body && Array.isArray(body.keys) ? body.keys : null;
    if (!keys || keys.length === 0 || keys.length > UPLOAD_URLS_MAX) {
      return json({ error: "keys must be a list of 1 to " + UPLOAD_URLS_MAX + " file paths" }, 400);
    }
    const bad = keys.find((k) => typeof k !== "string" || !isObjectKey(k) || !k.includes("/"));
    if (bad !== undefined) return json({ error: "bad file path " + String(bad) }, 400);
    const urls = [];
    for (const key of keys) urls.push({ key, url: await input.presign("PUT", key, { expiresIn: UPLOAD_URL_SECONDS }) });
    console.log("upload urls", keys.length, "under Input/" + keys[0].split("/")[0], "for", email);
    return json(urls);
  }

  if (path === "/api/submit" && method === "POST") {
    const body = await request.json();
    const yaml = body && typeof body.yaml === "string" ? body.yaml : "";
    if (yaml.trim() === "") return json({ error: "the request is empty" }, 400);
    const platform = runPlatform(yaml);
    if (platform === "") return json({ error: "the request has no run.platform, so it does not say where to run" }, 400);
    if (!Object.hasOwn(PLATFORMS, platform)) return json({ error: "unknown run.platform " + platform }, 400);
    if (!customer.platforms.includes(PLATFORMS[platform])) return json({ error: "run.platform " + platform + " is not offered here" }, 400);
    const refused = realBuckets(yaml);
    if (refused.length > 0) {
      return json({ error: "a request names buckets only as s3://Input/, s3://Output/ or s3://Models/, not " +
        refused.map((b) => "s3://" + b + "/").join(", ") }, 400);
    }
    const job = { site, yaml, email, settings: jobSettings(customer), platform };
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

async function submitRunPod(env, { site, yaml, email, settings, platform }) {
  if (!env.RUNPOD_API_KEY) return json({ error: "RUNPOD_API_KEY is not set on the run Worker" }, 500);
  const { customer, operator } = site;
  const endpoint = customer.runpod.endpoint;
  // The endpoint says which image and GPU pool the job gets; without it the run goes ahead
  // without a run section.
  const info = await readEndpoint(env, endpoint).catch((err) => {
    console.log("could not read endpoint", endpoint, "for the run section:", String(err));
    return null;
  });
  if (info) {
    const pools = (info.gpu && info.gpu.pools) || [];
    yaml = addRun(yaml, info.image, runSection(site, email, platform, {
      image: info.image, endpoint, gpu: pools.join(", "),
    }));
  }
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
async function submitRunPodPod(env, { site, yaml, email, settings, platform }) {
  if (!env.RUNPOD_POD_KEY) return json({ error: "RUNPOD_POD_KEY is not set on the run Worker" }, 500);
  const { customer, operator } = site;
  const auth = { authorization: "Bearer " + env.RUNPOD_POD_KEY };
  const epResp = await fetch(`${RUNPOD_API}/serverless/${customer.runpod.endpoint}`, { headers: auth });
  const epText = await epResp.text();
  if (!epResp.ok) return json({ error: `RunPod did not give the endpoint's settings (${epResp.status}): ${epText.slice(0, 500)}` }, 502);
  const endpoint = JSON.parse(epText);
  if (!endpoint.image) return json({ error: "the RunPod endpoint has no image" }, 502);
  yaml = addRun(yaml, endpoint.image, runSection(site, email, platform, {
    image: endpoint.image, endpoint: customer.runpod.endpoint, gpu: operator.pod.gpu,
  }));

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

async function submitModal(env, { site, yaml, email, settings, platform }) {
  if (!env.MODAL_PROXY_KEY || !env.MODAL_PROXY_SECRET) {
    return json({ error: "MODAL_PROXY_KEY and MODAL_PROXY_SECRET are not set on the run Worker" }, 500);
  }
  const { customer, operator } = site;
  if (!customer.modal.submit_url) return json({ error: "modal.submit_url is not set for " + customer.customer }, 500);
  // The deployed app's image can't be read from here; it is the customer's image, which image set
  // deploys and pushes to KV.
  yaml = addRun(yaml, customer.image, runSection(site, email, platform, {
    image: customer.image, environment: customer.modal.environment, gpu: operator.modal && operator.modal.gpu,
  }));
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

// readEndpoint reads the customer's serverless endpoint (its image, GPU pool and environment).
async function readEndpoint(env, endpoint) {
  const key = env.RUNPOD_POD_KEY || env.RUNPOD_API_KEY;
  const resp = await fetch(`${RUNPOD_API}/serverless/${endpoint}`, { headers: { authorization: "Bearer " + key } });
  const text = await resp.text();
  if (!resp.ok) throw new Error(`RunPod answered ${resp.status}: ${text.slice(0, 200)}`);
  return JSON.parse(text);
}

// runSection is what the Worker knows about a run when it submits it (SPEC.md 3.13): the fields
// every platform has, and the ones given for this platform.  Empty values are left out.
export function runSection(site, email, platform, fields) {
  const { customer, operator } = site;
  const run = {
    platform,
    customer: customer.customer,
    submitted_by: email,
    submitted_at: new Date().toISOString().replace(/\.\d+Z$/, "Z"),
    image: fields.image,
    config_commit: operator.config_commit,
    timeout_minutes: operator.job && operator.job.timeout_minutes,
    endpoint: fields.endpoint,
    environment: fields.environment,
    gpu: fields.gpu,
  };
  for (const key of Object.keys(run)) {
    if (run[key] === undefined || run[key] === null || run[key] === "") delete run[key];
  }
  return run;
}

// runPlatform reads run.platform from the request text: the top-level run section, in block style
// (as the page writes it) or as a one-line flow mapping.  It returns "" when there is none.
export function runPlatform(yaml) {
  const unquote = (v) => {
    v = v.replace(/\s+#.*$/, "").trim();
    const m = /^"((?:[^"\\]|\\.)*)"$|^'((?:[^']|'')*)'$/.exec(v);
    if (!m) return v;
    return m[1] !== undefined ? JSON.parse('"' + m[1] + '"') : m[2].replace(/''/g, "'");
  };
  let inRun = false;
  for (const line of yaml.replace(/\r\n/g, "\n").split("\n")) {
    const top = /^run\s*:(.*)$/.exec(line);
    if (top) {
      const flow = /^\s*\{(.*)\}\s*(#.*)?$/.exec(top[1]);
      if (flow) {
        const m = /(?:^|,)\s*platform\s*:\s*([^,]*)/.exec(flow[1]);
        return m ? unquote(m[1]) : "";
      }
      inRun = true;
      continue;
    }
    if (!inRun) continue;
    if (line.trim() === "" || /^\s*#/.test(line)) continue;
    if (!/^[ \t]/.test(line)) break;
    const m = /^[ \t]+platform\s*:(.*)$/.exec(line);
    if (m) return unquote(m[1]);
  }
  return "";
}

// addRun gives the request a run section, replacing any it had, if image's tag reads one.  An
// older image decodes requests strictly and knows no run section, so for it the section the
// template gave is removed.
export function addRun(yaml, image, run) {
  if (!takesRunSection(image)) return withoutRunSection(yaml) + "\n";
  return withRunSection(yaml, run);
}

// takesRunSection says whether image (repository:vX.Y.Z) is RUN_SECTION_FROM or later.
export function takesRunSection(image) {
  const version = (tag) => {
    const m = /^v(\d+)\.(\d+)\.(\d+)$/.exec(tag || "");
    return m ? m.slice(1).map(Number) : null;
  };
  const have = version(String(image || "").split(":").pop());
  const from = version(RUN_SECTION_FROM);
  if (!have) return false;
  for (let i = 0; i < 3; i++) {
    if (have[i] !== from[i]) return have[i] > from[i];
  }
  return true;
}

// withRunSection removes a top-level run section from the request text, keeping everything else as
// the user wrote it, and appends run as a new one.  Strings are written as JSON strings, which
// YAML reads as double-quoted scalars, so no value can change the YAML around it.
export function withRunSection(yaml, run) {
  const lines = Object.entries(run).map(([k, v]) => `  ${k}: ${typeof v === "number" ? v : yamlScalar(String(v))}`);
  return withoutRunSection(yaml) + "\nrun:\n" + lines.join("\n") + "\n";
}

// withoutRunSection is the request text with its top-level run section removed and trailing blank
// lines dropped, with no final newline.
export function withoutRunSection(yaml) {
  const kept = [];
  let inRun = false;
  for (const line of yaml.replace(/\r\n/g, "\n").split("\n")) {
    if (/^run\s*:/.test(line)) {
      inRun = true;
      continue;
    }
    if (inRun && (line.trim() === "" || /^[ \t]/.test(line))) continue;
    inRun = false;
    kept.push(line);
  }
  while (kept.length > 0 && kept[kept.length - 1].trim() === "") kept.pop();
  return kept.join("\n");
}

// yamlScalar writes a string plain when YAML reads it back as the same string, and quoted
// otherwise: when it is empty, starts with a YAML indicator, holds ": " or " #", or would be
// read as a number, boolean or null.
export function yamlScalar(s) {
  const plain = /^[A-Za-z0-9_.\/][^\n]*$/.test(s) && !/: |:$| #|\s$/.test(s) &&
    !/^([-+]?(\d[\d_]*(\.\d*)?([eE][-+]?\d+)?|\.\d+|0x[0-9a-fA-F]+|0o[0-7]+|\.inf|\.nan)|y|n|yes|no|on|off|true|false|null|~)$/i.test(s);
  return plain ? s : JSON.stringify(s);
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
