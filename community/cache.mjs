const memoryPolicies = new WeakMap();
const memoryRemoteConfigs = new WeakMap();

export function getEdgeCache(env) {
  const candidate = env?.RESPONSE_CACHE || globalThis.caches?.default || null;
  if (
    candidate &&
    typeof candidate.match === 'function' &&
    typeof candidate.put === 'function' &&
    typeof candidate.delete === 'function'
  ) {
    return candidate;
  }
  return null;
}

export function buildCacheRequest(env, keyPath) {
  const host = new URL(env.PUBLIC_ORIGIN).host;
  const cleanKey = String(keyPath || '').replace(/^\/+/, '');
  return new Request(`https://${host}/__edge_cache/${cleanKey}`, {method: 'GET'});
}

export async function readCachedJson(env, keyPath) {
  const cache = getEdgeCache(env);
  if (!cache) return null;
  try {
    const matched = await cache.match(buildCacheRequest(env, keyPath));
    if (!matched) return null;
    return await matched.json();
  } catch {
    return null;
  }
}

export async function writeCachedJson(env, keyPath, data, ttlSeconds = 30) {
  const cache = getEdgeCache(env);
  if (!cache) return false;
  try {
    const response = new Response(JSON.stringify(data), {
      status: 200,
      headers: {
        'Content-Type': 'application/json; charset=utf-8',
        'Cache-Control': `public, max-age=${ttlSeconds}`,
      },
    });
    await cache.put(buildCacheRequest(env, keyPath), response);
    return true;
  } catch {
    return false;
  }
}

export async function readCachedResponse(env, keyPath) {
  const cache = getEdgeCache(env);
  if (!cache) return null;
  try {
    return (await cache.match(buildCacheRequest(env, keyPath))) || null;
  } catch {
    return null;
  }
}

export async function writeCachedResponse(env, keyPath, response, ttlSeconds = 300) {
  const cache = getEdgeCache(env);
  if (!cache || !response) return false;
  try {
    const cloned = response.clone();
    const headers = new Headers(cloned.headers);
    headers.set('Cache-Control', `public, max-age=${ttlSeconds}`);
    const toStore = new Response(cloned.body, {
      status: cloned.status,
      statusText: cloned.statusText,
      headers,
    });
    await cache.put(buildCacheRequest(env, keyPath), toStore);
    return true;
  } catch {
    return false;
  }
}

export async function purgeCachedKeys(env, keyPaths) {
  const cache = getEdgeCache(env);
  if (!cache || !Array.isArray(keyPaths) || keyPaths.length === 0) return;
  try {
    await Promise.allSettled(keyPaths.map(k => cache.delete(buildCacheRequest(env, k))));
  } catch {}
}

export function getMemoryPolicy(db, nowMs = Date.now()) {
  if (!db || (typeof db !== 'object' && typeof db !== 'function')) return null;
  const entry = memoryPolicies.get(db);
  if (!entry) return null;
  if (entry.expiresAt <= nowMs) {
    memoryPolicies.delete(db);
    return null;
  }
  return entry.value;
}

export function setMemoryPolicy(db, value, ttlMs = 15_000, nowMs = Date.now()) {
  if (!db || (typeof db !== 'object' && typeof db !== 'function')) return;
  memoryPolicies.set(db, {value, expiresAt: nowMs + ttlMs});
}

export function clearMemoryPolicy(db) {
  if (!db || (typeof db !== 'object' && typeof db !== 'function')) return;
  memoryPolicies.delete(db);
}

export function getMemoryRemoteConfig(db, nowMs = Date.now()) {
  if (!db || (typeof db !== 'object' && typeof db !== 'function')) return null;
  const entry = memoryRemoteConfigs.get(db);
  if (!entry) return null;
  if (entry.expiresAt <= nowMs) {
    memoryRemoteConfigs.delete(db);
    return null;
  }
  return entry.value;
}

export function setMemoryRemoteConfig(db, value, ttlMs = 30_000, nowMs = Date.now()) {
  if (!db || (typeof db !== 'object' && typeof db !== 'function')) return;
  memoryRemoteConfigs.set(db, {value, expiresAt: nowMs + ttlMs});
}

export function clearMemoryRemoteConfig(db) {
  if (!db || (typeof db !== 'object' && typeof db !== 'function')) return;
  memoryRemoteConfigs.delete(db);
}
