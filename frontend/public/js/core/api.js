// fetch wrapper: JSON in and out, same origin, errors typed by the API's
// error kind (tech/03) plus a separate "network" kind.

export class ApiError extends Error {
  constructor(status, kind, message, fields = {}) {
    super(message);
    this.status = status;
    this.kind = kind;
    this.fields = fields;
  }
}

export async function api(method, path, body) {
  const options = { method, credentials: 'same-origin', headers: {} };
  if (body !== undefined) {
    options.headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify(body);
  }
  let res;
  try {
    res = await fetch(path, options);
  } catch {
    throw new ApiError(0, 'network', 'No connection to the server. Please try again.');
  }
  if (res.status === 204) return null;
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    const e = data?.error ?? {};
    throw new ApiError(res.status, e.kind ?? 'server_error', e.message ?? 'Something went wrong.', e.fields ?? {});
  }
  return data;
}
