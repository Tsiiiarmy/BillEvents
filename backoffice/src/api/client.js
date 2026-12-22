// The ONE place that talks to the BillEvents API. Pages never call fetch directly.
export const API_URL = (import.meta.env.VITE_API_URL ?? 'http://localhost:8080').replace(/\/$/, '')

export class ApiError extends Error {
  constructor(status, body) {
    super(body?.error ?? `Request failed (${status})`)
    this.status = status             // 0 = never reached the server
    this.fields = body?.fields ?? {}
  }
}

// What to do when the server says "your session is gone". useSession plugs in here.
let unauthorized = () => {}
export const onUnauthorized = (fn) => { unauthorized = fn }

// One request with a timeout. `read` turns a good response into the value we return.
// quiet: true = a 401 here is an ordinary answer (wrong password), not a lost session.
async function request(path, { method = 'GET', body, signal, timeout, quiet }, read) {
  const ctrl = new AbortController()
  const timer = setTimeout(() => ctrl.abort(), timeout)
  signal?.addEventListener('abort', () => ctrl.abort())

  try {
    const res = await fetch(API_URL + path, {
      method,
      credentials: 'include', // send the session cookie; this page can't read it, only carry it
      headers: body ? { 'Content-Type': 'application/json' } : undefined,
      signal: ctrl.signal,
      body: body ? JSON.stringify(body) : undefined,
    })
    if (res.status === 401 && !quiet) unauthorized() // signed out elsewhere, or the session expired
    if (!res.ok) throw new ApiError(res.status, await res.json().catch(() => null))
    return await read(res)
  } catch (err) {
    if (err instanceof ApiError) throw err
    throw new ApiError(0, {
      error: ctrl.signal.aborted
        ? 'The server took too long to answer. Try again.'
        : 'Can’t reach the server. Check that the API is running.',
    })
  } finally {
    clearTimeout(timer)
  }
}

/** A JSON request. */
export const api = (path, { timeout = 15000, ...opts } = {}) =>
  request(path, { timeout, ...opts }, (res) => res.json().catch(() => null))

/**
 * A protected FILE, as a Blob. A plain <img src> can't be trusted to carry the session
 * across sites, so we fetch the bytes ourselves and show them from memory.
 */
export const apiBlob = (path, { timeout = 60000, ...opts } = {}) =>
  request(path, { timeout, ...opts }, (res) => res.blob())