import { apiPrefix } from './domain'

declare global {
  interface Window {
    TM_CONFIG?: { apiBase: string }
    TM_BRAND?: { name: string; logo: boolean; version: number }
  }
}

export class ApiError extends Error {
  status: number
  code?: string
  constructor(status: number, code?: string) {
    super('Request failed')
    this.status = status
    this.code = code
  }
}

export function apiUrl(path: string) {
  return apiPrefix(window.TM_CONFIG?.apiBase) + path
}

export async function request(path: string, signal?: AbortSignal, body?: unknown, method?: string, reason?: string) {
  const response = await fetch(apiUrl(path), {
    credentials: 'same-origin', mode: 'same-origin', cache: 'no-store', signal,
    method: method ?? (body === undefined ? 'GET' : 'POST'),
    headers: {
      ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
      ...(reason ? { 'X-Change-Reason': reason } : {}),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (!response.ok) {
    if (response.status === 401 && !signal?.aborted &&
        (!path.startsWith('/auth/') || path === '/auth/menuList/' || path === '/auth/logout/')) {
      window.dispatchEvent(new Event('tm-session-expired'))
    }
    const problem = await response.json().catch(() => null)
    throw new ApiError(response.status, problem?.error?.code)
  }
  return response
}

export async function json<T>(path: string, signal?: AbortSignal, body?: unknown): Promise<T> {
  return (await request(path, signal, body)).json()
}

// Some lookup lists contain a valid ID of zero. Cursor pages only include IDs above the cursor.
export async function collection<T>(path: string, signal: AbortSignal, mode: 'cursor' | 'offset' = 'cursor') {
  const rows: T[] = []
  let after = 0
  do {
    const response = await request(path + (path.includes('?') ? '&' : '?') +
      (mode === 'cursor' ? 'pagination=cursor&limit=200&after=' : 'limit=200&offset=') + after, signal)
    const page: T[] = await response.json()
    if (!Array.isArray(page)) throw Error('Unexpected list response')
    rows.push(...page)
    const next = response.headers.get(mode === 'cursor' ? 'X-Next-Cursor' : 'X-Next-Offset')
    if (!next) return rows
    if (!Number.isSafeInteger(Number(next)) || Number(next) <= after) throw Error('Invalid cursor')
    after = Number(next)
  } while (!signal.aborted)
  throw signal.reason
}
