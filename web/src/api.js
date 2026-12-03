export function token() {
  return localStorage.getItem('channelgo_token') || '';
}

export function role() {
  return localStorage.getItem('channelgo_role') || 'readonly';
}

export function setSession(nextToken, nextRole) {
  localStorage.setItem('channelgo_token', nextToken);
  localStorage.setItem('channelgo_role', nextRole);
}

export function clearSession() {
  localStorage.removeItem('channelgo_token');
  localStorage.removeItem('channelgo_role');
}

export async function api(method, path, body) {
  const headers = { 'Content-Type': 'application/json' };
  if (token()) headers.Authorization = 'Bearer ' + token();
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const out = await res.json();
  if (!out.ok) {
    const err = new Error(out.message || out.code);
    err.code = out.code;
    throw err;
  }
  return out.data;
}

export function query(params) {
  return new URLSearchParams(params).toString();
}
