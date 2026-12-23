// The ONE place that talks to the BillEvents API. Pages never call fetch directly.
export const API_URL = (import.meta.env.VITE_API_URL ?? 'http://localhost:8080').replace(/\/$/, '')

// ApiError carries the HTTP status and, for 422, which fields were wrong.
export class ApiError extends Error {
  constructor(status, body) {
    super(body?.error ?? `Request failed (${status})`)
    this.status = status             // 0 = never reached the server
    this.fields = body?.fields ?? {} // e.g. { email: 'enter a valid email address' }
  }
}

// What to do when the server says "your session is gone". useAuth plugs in here.
let unauthorized = () => {}
export const onUnauthorized = (fn) => { unauthorized = fn }

// quiet: true = a 401 here is an ordinary answer (wrong password), not a lost session.
export async function api(path, { method = 'GET', body, form, headers, signal, timeout = 15000, quiet } = {}) {
  const ctrl = new AbortController()
  const timer = setTimeout(() => ctrl.abort(), timeout) // never wait forever
  signal?.addEventListener('abort', () => ctrl.abort())

  try {
    const res = await fetch(API_URL + path, {
      method,
      signal: ctrl.signal,
      credentials: 'include', // send the session cookie; this page can't read it, only carry it
      headers: { ...(body ? { 'Content-Type': 'application/json' } : {}), ...headers },
      body: form ?? (body ? JSON.stringify(body) : undefined), // "form" is a FormData that carries a file
    })
    const data = await res.json().catch(() => null)
    if (res.status === 401 && !quiet) unauthorized()
    if (!res.ok) throw new ApiError(res.status, data)
    return data
  } catch (err) {
    if (err instanceof ApiError) throw err
    throw new ApiError(0, {
      error: ctrl.signal.aborted
        ? 'The server took too long to answer. Please try again.'
        : 'Can’t reach the server. Check your connection and try again.',
    })
  } finally {
    clearTimeout(timer)
  }
}

// "/media/abc.jpg" (what the API returns) → a full address the browser can load.
export const mediaUrl = (path) => (path ? API_URL + path : null)