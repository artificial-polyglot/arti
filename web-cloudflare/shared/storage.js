// storage.js
// A bucket reached through the S3 API (R2's, or AWS S3's), with the same methods and result
// shapes as the R2 binding the Workers used before: list, get, head, put and delete.  The
// Workers' code is unchanged apart from where a bucket comes from.  See cmd/article/SPEC.md 3.12.
//
// Requests are signed with AWS Signature Version 4, using crypto.subtle.  The payload is not
// hashed (UNSIGNED-PAYLOAD), which R2 and S3 both accept over HTTPS.

const SERVICE = "s3";

// openBucket returns a bucket object for name.  storage is the operator record's storage section
// ({endpoint, region}); keys are {accessKeyId, secretAccessKey}.
export function openBucket(storage, keys, name) {
  if (!storage?.endpoint || !name) throw new Error("storage.endpoint and a bucket name are required");
  if (!keys?.accessKeyId || !keys?.secretAccessKey) throw new Error("S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY are not set on this Worker");
  const signer = { region: storage.region || "auto", ...keys };
  const base = storage.endpoint.replace(/\/+$/, "") + "/" + encodeURIComponent(name);

  async function send(method, key, { query = {}, headers = {}, body } = {}) {
    const url = new URL(base + (key === undefined ? "" : "/" + encodeKey(key)));
    for (const [k, v] of Object.entries(query)) if (v !== undefined && v !== null) url.searchParams.set(k, String(v));
    const signed = await sign(signer, method, url, headers);
    return fetch(url.toString(), { method, headers: signed, body });
  }

  return {
    name,

    // list({prefix, delimiter, cursor, limit}) ->
    //   {objects: [{key, size, uploaded, etag}], delimitedPrefixes: ["folder/", ...], truncated, cursor}
    async list({ prefix = "", delimiter, cursor, limit = 1000 } = {}) {
      const resp = await send("GET", undefined, {
        query: { "list-type": "2", prefix, delimiter, "max-keys": Math.min(limit, 1000), "continuation-token": cursor },
      });
      if (!resp.ok) throw await storageError(resp, `list ${name}/${prefix}`);
      return parseList(await resp.text());
    },

    // get(key, {range: {offset, length} | {suffix}}) -> object with body, or null if missing
    async get(key, { range } = {}) {
      const headers = {};
      if (range) headers.range = rangeHeader(range);
      const resp = await send("GET", key, { headers });
      if (resp.status === 404) return null;
      if (!resp.ok) throw await storageError(resp, `get ${name}/${key}`);
      return objectFrom(key, resp, resp.body);
    },

    // head(key) -> object without body, or null if missing
    async head(key) {
      const resp = await send("HEAD", key);
      if (resp.status === 404) return null;
      if (!resp.ok) throw await storageError(resp, `head ${name}/${key}`);
      return objectFrom(key, resp, null);
    },

    // put(key, value, {httpMetadata: {contentType}}).  S3 needs the length of a streamed body:
    // pass a FixedLengthStream, or a request body that came with Content-Length.
    async put(key, value, { httpMetadata } = {}) {
      const headers = {};
      if (httpMetadata?.contentType) headers["content-type"] = httpMetadata.contentType;
      const resp = await send("PUT", key, { headers, body: value });
      if (!resp.ok) throw await storageError(resp, `put ${name}/${key}`);
    },

    // delete(key or [keys]): one request per key, a few at a time.  S3's batch delete needs an
    // MD5 of the request, which crypto.subtle has no standard way to make.
    async delete(keys) {
      const list = Array.isArray(keys) ? keys : [keys];
      for (let i = 0; i < list.length; i += DELETE_CONCURRENCY) {
        await Promise.all(
          list.slice(i, i + DELETE_CONCURRENCY).map(async (key) => {
            const resp = await send("DELETE", key);
            if (!resp.ok && resp.status !== 404) throw await storageError(resp, `delete ${name}/${key}`);
          }),
        );
      }
    },
  };
}

const DELETE_CONCURRENCY = 6;

// The response headers an R2 object's writeHttpMetadata copied.
const METADATA_HEADERS = ["content-type", "content-language", "content-disposition", "content-encoding", "cache-control", "expires"];

function objectFrom(key, resp, body) {
  const h = resp.headers;
  const contentRange = h.get("content-range"); // bytes a-b/total, on a range read
  const size = contentRange ? Number(contentRange.split("/")[1]) : Number(h.get("content-length") || 0);
  const lastModified = h.get("last-modified");
  return {
    key,
    size,
    uploaded: lastModified ? new Date(lastModified) : null,
    httpEtag: h.get("etag") || "",
    body,
    writeHttpMetadata(headers) {
      for (const name of METADATA_HEADERS) {
        const value = h.get(name);
        if (value) headers.set(name, value);
      }
    },
    text: () => resp.text(),
    json: () => resp.json(),
    arrayBuffer: () => resp.arrayBuffer(),
  };
}

function rangeHeader(range) {
  if (range.suffix !== undefined) return `bytes=-${range.suffix}`;
  const end = range.length !== undefined ? range.offset + range.length - 1 : "";
  return `bytes=${range.offset || 0}-${end}`;
}

async function storageError(resp, what) {
  const text = await resp.text().catch(() => "");
  const code = /<Code>([^<]*)<\/Code>/.exec(text)?.[1] || "";
  return new Error(`storage: ${what}: ${resp.status} ${code}`.trim());
}

// ---- ListObjectsV2 XML ----

export function parseList(xml) {
  const objects = [];
  for (const [, block] of xml.matchAll(/<Contents>([\s\S]*?)<\/Contents>/g)) {
    objects.push({
      key: xmlText(block, "Key"),
      size: Number(xmlText(block, "Size") || 0),
      uploaded: new Date(xmlText(block, "LastModified")),
      etag: xmlText(block, "ETag"),
    });
  }
  const delimitedPrefixes = [];
  for (const [, block] of xml.matchAll(/<CommonPrefixes>([\s\S]*?)<\/CommonPrefixes>/g)) {
    delimitedPrefixes.push(xmlText(block, "Prefix"));
  }
  const truncated = xmlText(xml, "IsTruncated") === "true";
  return { objects, delimitedPrefixes, truncated, cursor: truncated ? xmlText(xml, "NextContinuationToken") : undefined };
}

function xmlText(xml, tag) {
  const m = new RegExp(`<${tag}>([\\s\\S]*?)</${tag}>`).exec(xml);
  return m ? decodeXml(m[1]) : "";
}

function decodeXml(s) {
  return s.replace(/&(#x[0-9a-fA-F]+|#[0-9]+|amp|lt|gt|quot|apos);/g, (_, e) => {
    if (e[0] === "#") return String.fromCodePoint(e[1] === "x" ? parseInt(e.slice(2), 16) : parseInt(e.slice(1), 10));
    return { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'" }[e];
  });
}

// ---- Signature Version 4 ----

// encodeKey encodes an object key for a URL path: every byte but A-Z a-z 0-9 - _ . ~ and /.
export function encodeKey(key) {
  return key.split("/").map(uriEncode).join("/");
}

function uriEncode(s) {
  return encodeURIComponent(s).replace(/[!'()*]/g, (c) => "%" + c.charCodeAt(0).toString(16).toUpperCase());
}

const encoder = new TextEncoder();

// sign returns the request headers with the SigV4 Authorization header added.  now is for tests.
export async function sign({ region, accessKeyId, secretAccessKey }, method, url, headers = {}, now = new Date()) {
  const amzDate = now.toISOString().replace(/[:-]|\.\d{3}/g, ""); // 20261212T034602Z
  const day = amzDate.slice(0, 8);
  const all = { ...lower(headers), host: url.host, "x-amz-content-sha256": "UNSIGNED-PAYLOAD", "x-amz-date": amzDate };
  const signedNames = Object.keys(all).sort();
  const canonicalHeaders = signedNames.map((n) => `${n}:${String(all[n]).trim().replace(/\s+/g, " ")}\n`).join("");
  const canonicalQuery = [...url.searchParams.entries()]
    .map(([k, v]) => [uriEncode(k), uriEncode(v)])
    .sort((a, b) => (a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : a[1] < b[1] ? -1 : a[1] > b[1] ? 1 : 0))
    .map(([k, v]) => `${k}=${v}`)
    .join("&");
  const canonicalRequest = [method, url.pathname, canonicalQuery, canonicalHeaders, signedNames.join(";"), "UNSIGNED-PAYLOAD"].join("\n");
  const scope = `${day}/${region}/${SERVICE}/aws4_request`;
  const stringToSign = ["AWS4-HMAC-SHA256", amzDate, scope, await sha256Hex(canonicalRequest)].join("\n");
  let key = await hmac(encoder.encode("AWS4" + secretAccessKey), day);
  for (const part of [region, SERVICE, "aws4_request"]) key = await hmac(key, part);
  const signature = hex(await hmac(key, stringToSign));
  all.authorization = `AWS4-HMAC-SHA256 Credential=${accessKeyId}/${scope}, SignedHeaders=${signedNames.join(";")}, Signature=${signature}`;
  delete all.host; // fetch sets it
  return all;
}

function lower(headers) {
  return Object.fromEntries(Object.entries(headers).map(([k, v]) => [k.toLowerCase(), v]));
}

async function hmac(keyBytes, text) {
  const key = await crypto.subtle.importKey("raw", keyBytes, { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  return new Uint8Array(await crypto.subtle.sign("HMAC", key, encoder.encode(text)));
}

async function sha256Hex(text) {
  return hex(new Uint8Array(await crypto.subtle.digest("SHA-256", encoder.encode(text))));
}

function hex(bytes) {
  return [...bytes].map((b) => b.toString(16).padStart(2, "0")).join("");
}
