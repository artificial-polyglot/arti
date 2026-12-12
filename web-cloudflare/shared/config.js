// config.js
// Finds the customer a request is for, from its hostname, in the arti-config Workers KV namespace
// that article config push writes (cmd/article/SPEC.md 3.3 and O1):
//
//   host:<hostname>  -> the customer's name
//   customer:<name>  -> {customer, buckets: {input, output, models}, platforms, runpod, modal}
//   operator         -> {storage: {endpoint, region}, job, pod, modal, config_commit}
//
// Records are cached in the Worker for one minute, so a push takes effect within a minute
// without a redeploy.

const CACHE_MS = 60 * 1000;
const cache = new Map(); // KV key -> {at, value}

async function cachedJson(kv, key) {
  const hit = cache.get(key);
  if (hit && Date.now() - hit.at < CACHE_MS) return hit.value;
  const text = await kv.get(key);
  const value = text === null ? null : key.startsWith("host:") ? text : JSON.parse(text);
  cache.set(key, { at: Date.now(), value });
  return value;
}

// siteFor returns {customer, operator} for the request's hostname, or null if no customer has
// that hostname.  env.ARTI_CONFIG is the KV binding.
export async function siteFor(request, env) {
  if (!env.ARTI_CONFIG) throw new Error("the ARTI_CONFIG KV binding is missing; deploy with article workers deploy");
  const host = new URL(request.url).hostname;
  const name = await cachedJson(env.ARTI_CONFIG, "host:" + host);
  if (!name) return null;
  const [customer, operator] = await Promise.all([
    cachedJson(env.ARTI_CONFIG, "customer:" + name),
    cachedJson(env.ARTI_CONFIG, "operator"),
  ]);
  if (!customer || !operator) throw new Error(`the configuration for ${host} is incomplete; run article config push`);
  return { customer, operator };
}

// s3Keys reads the operator's S3 key from the Worker's secrets.
export function s3Keys(env) {
  return { accessKeyId: env.S3_ACCESS_KEY_ID, secretAccessKey: env.S3_SECRET_ACCESS_KEY };
}
