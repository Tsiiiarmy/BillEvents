import { getSession, signOut } from '../hooks/useSession'

// The ONE place that talks to the BillEvents API. Pages never call fetch directly.
export const API_URL = (import.meta.env.VITE_API_URL ?? 'http://localhost:8080').replace(/\/$/, '')

export class ApiError extends Error {
  constructor(status, body) {
    super(body?.error ?? `Request failed (${status})`)
    this.status = status             // 0 = never reached the server
    this.fields = body?.fields ?? {}
  }
}

// Who is asking: the staff key and the staff member's name.
function authHeaders(key) {
  const session = getSession()
  const token = key ?? session?.key
  const headers = {}
  if (token) headers.Authorization = `Bearer ${token}`
  if (session?.name) headers['X-Staff-Name'] = session.name
  return headers
}

// One request with a timeout. `read` turns a good response into the value we return.
async function request(path, { method = 'GET', body, signal, timeout, key }, read) {
  const headers = authHeaders(key)
  if (body) headers['Content-Type'] = 'application/json'

  const ctrl = new AbortController()
  const timer = setTimeout(() => ctrl.abort(), timeout)
  signal?.addEventListener('abort', () => ctrl.abort())

  try {
    const res = await fetch(API_URL + path, { method, headers, signal: ctrl.signal, body: body ? JSON.stringify(body) : undefined })
    if (res.status === 401 && !key) signOut() // the key stopped working: back to sign-in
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

/** A JSON request. `key` is only passed at sign-in, to test a key before we store it. */
export const api = (path, { timeout = 15000, ...opts } = {}) =>
  request(path, { timeout, ...opts }, (res) => res.json().catch(() => null))

/**
 * A protected FILE, as a Blob. A plain <img src> or link can't send the staff key,
 * so we fetch the bytes ourselves and show them from memory.
 */
export const apiBlob = (path, { timeout = 60000, ...opts } = {}) =>
  request(path, { timeout, ...opts }, (res) => res.blob())