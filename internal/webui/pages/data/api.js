function urlFor(show, item, params = {}) {
  const prefix = show ? "/workbench/shows/" + encodeURIComponent(show) : "/workbench";
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== "" && value !== undefined && value !== null) query.set(key, value);
  }
  return prefix + "/" + item + (query.size ? "?" + query : "");
}

export function sourceLink(show, scope) {
  const query = new URLSearchParams();
  for (const [name, value] of Object.entries(scope)) {
    if (value !== "" && value !== null) query.set(name, value);
  }
  return "/shows/" + encodeURIComponent(show) + "/evidence" + (query.size ? "?" + query : "");
}

export function briefingLink(show, scope, filters) {
  return urlFor(show, "briefing", {...scope, ...filters});
}

export function reviewCSVLink(show, scope, filters) {
  return urlFor(show, "review.csv", {...scope, ...filters});
}

export class Problem extends Error {
  constructor(status, reason) {
    super(reason);
    this.status = status;
  }
}

export async function request(path, options) {
  const response = await fetch(path, {
    cache: "no-store",
    ...options,
  });
  if (!response.ok) {
    const data = await response.json().catch(() => null);
    throw new Problem(response.status, data?.error ?? "服务返回 " + response.status);
  }
  return response.json();
}

export async function showList() {
  const answer = await request("/shows");
  return answer.shows ?? [];
}

export function desk(show, scope) {
  return request(urlFor(show, "view", scope));
}

export function timeline(show, scope, options) {
  return request(urlFor(show, "timeline", {...scope, ...options}));
}

export function readNotes(show) {
  return request(urlFor(show, "notes"));
}

function json(method, value) {
  return {method, body: JSON.stringify(value), headers: {"Content-Type": "application/json"}};
}

export function addNote(show, payload) {
  return request(urlFor(show, "notes"), json("POST", payload));
}

export function setNote(show, id, payload) {
  return request(urlFor(show, "notes/" + encodeURIComponent(id)), json("PATCH", payload));
}

export function confirmSource(show, payload) {
  return request(urlFor(show, "confirmations"), json("POST", payload));
}

export function inspectFile(raw) {
  return request(urlFor(null, "preview"), {
    method: "POST",
    body: raw,
    headers: {"Content-Type": "application/json"},
  });
}

export function publishFile(raw) {
  return request("/shows", {
    method: "POST",
    body: raw,
    headers: {"Content-Type": "application/json"},
  });
}

