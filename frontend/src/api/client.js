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

export async function api(path, { method = 'GET', body, signal, timeout = 15000 } = {}) {
  const ctrl = new AbortController()
  const timer = setTimeout(() => ctrl.abort(), timeout) // never wait forever (checklist: Timeouts)
  signal?.addEventListener('abort', () => ctrl.abort())

  try {
    const res = await fetch(API_URL + path, {
      method,
      signal: ctrl.signal,
      headers: body ? { 'Content-Type': 'application/json' } : undefined,
      body: body ? JSON.stringify(body) : undefined,
    })
    const data = await res.json().catch(() => null) // our errors are JSON, but be safe
    if (!res.ok) throw new ApiError(res.status, data)
    return data
  } catch (err) {
    if (err instanceof ApiError) throw err
    // fetch itself failed: no internet, server down, CORS blocked, or our timeout
    throw new ApiError(0, {
      error: ctrl.signal.aborted
        ? 'The server took too long to answer. Please try again.'
        : 'Can’t reach the server. Check your connection and try again.',
    })
  } finally {
    clearTimeout(timer)
  }
}