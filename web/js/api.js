let onUnauthorized = null;

export function setUnauthorizedHandler(fn) {
  onUnauthorized = fn;
}

async function request(path, opts = {}) {
  const res = await fetch(path, {
    credentials: "same-origin",
    headers: opts.body ? { "Content-Type": "application/json", ...(opts.headers || {}) } : opts.headers,
    ...opts,
  });
  let data = null;
  const ct = res.headers.get("content-type") || "";
  if (ct.includes("application/json")) {
    data = await res.json().catch(() => null);
  }
  if (res.status === 401 && !opts.skipAuthRedirect && onUnauthorized) {
    onUnauthorized();
  }
  if (!res.ok) {
    const err = new Error(data?.error || `HTTP ${res.status}`);
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data;
}

export const api = {
  serverInfo: () => request("/api/v1/server/info", { skipAuthRedirect: true }),
  me: () => request("/api/v1/auth/me", { skipAuthRedirect: true }),
  login: (username, password) =>
    request("/api/v1/auth/login", {
      method: "POST",
      body: JSON.stringify({ username, password }),
      skipAuthRedirect: true,
    }),
  logout: () => request("/api/v1/auth/logout", { method: "POST" }),
  browse: ({ folder = "", q = "", filter = "all", sort = "recent", flat = false, offset = 0, limit = 80 } = {}) => {
    const p = new URLSearchParams();
    if (folder) p.set("folder", folder);
    if (q) p.set("q", q);
    if (filter && filter !== "all") p.set("filter", filter);
    if (sort) p.set("sort", sort);
    if (flat) p.set("flat", "1");
    if (offset > 0) p.set("offset", String(offset));
    if (limit > 0) p.set("limit", String(limit));
    return request(`/api/v1/library?${p.toString()}`);
  },
  continueWatching: (limit = 20) => request(`/api/v1/continue?limit=${limit}`),
  rescan: () => request("/api/v1/library/rescan", { method: "POST" }),
  mediaDetail: (id) => request(`/api/v1/media/${encodeURIComponent(id)}`),
  deleteMedia: (id) =>
    request(`/api/v1/media/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  saveProgress: (id, positionSec, durationSec) =>
    request(`/api/v1/media/${encodeURIComponent(id)}/progress`, {
      method: "POST",
      keepalive: true,
      body: JSON.stringify({ position_sec: positionSec, duration_sec: durationSec }),
    }),
  setFavorite: (id, value) =>
    request(`/api/v1/media/${encodeURIComponent(id)}/favorite`, {
      method: "POST",
      body: JSON.stringify({ value }),
    }),
  setWatched: (id, value) =>
    request(`/api/v1/media/${encodeURIComponent(id)}/watched`, {
      method: "POST",
      body: JSON.stringify({ value }),
    }),
  approvePair: (code) =>
    request("/api/v1/auth/pair/approve", {
      method: "POST",
      body: JSON.stringify({ code }),
    }),
  trickplayInfo: (id, durationSec = 0) => {
    const suffix = durationSec > 0 ? `?duration=${Math.floor(durationSec)}` : "";
    return request(`/api/v1/trickplay/${encodeURIComponent(id)}${suffix}`);
  },
  startSubtitlesRU: (id, fromSec = 0, durationSec = 0) =>
    request(`/api/v1/subtitles/${encodeURIComponent(id)}/ru/start?from=${Math.max(0, Math.floor(fromSec))}&duration=${Math.max(0, Math.floor(durationSec))}`, {
      method: "POST",
      body: "{}",
    }),
  pollSubtitlesRU: (id, posSec = 0) =>
    request(`/api/v1/subtitles/${encodeURIComponent(id)}/ru?pos=${Math.max(0, Math.floor(posSec))}`),
};
