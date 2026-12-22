class ApiError extends Error {
  constructor(message, status) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

let unauthorizedHandler = null

export function setUnauthorizedHandler(handler) {
  unauthorizedHandler = handler
}

async function request(path, options = {}) {
  const { skipAuthRedirect = false, ...fetchOptions } = options
  const response = await fetch(path, {
    credentials: 'same-origin',
    ...fetchOptions,
    headers: fetchOptions.body
      ? { 'Content-Type': 'application/json', ...fetchOptions.headers }
      : fetchOptions.headers,
  })

  if (response.status === 204) return null

  const contentType = response.headers.get('content-type') || ''
  const body = contentType.includes('application/json')
    ? await response.json()
    : { error: await response.text() }

  if (!response.ok) {
    if (response.status === 401 && !skipAuthRedirect && unauthorizedHandler) {
      unauthorizedHandler(body.error || '登录已过期，请重新登录')
    }
    throw new ApiError(body.error || '请求失败，请稍后重试', response.status)
  }
  return body
}

export function getAuthStatus() {
  return request('/api/auth/status', { skipAuthRedirect: true })
}

export function login(username, password) {
  return request('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username, password }),
    skipAuthRedirect: true,
  })
}

export function logout() {
  return request('/api/auth/logout', {
    method: 'POST',
    skipAuthRedirect: true,
  })
}

export function listBookmarks() {
  return request('/api/bookmarks')
}

export function createBookmark(payload) {
  return request('/api/bookmarks', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
}

export function updateBookmark(id, payload) {
  return request(`/api/bookmarks/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  })
}

export function deleteBookmark(id) {
  return request(`/api/bookmarks/${id}`, { method: 'DELETE' })
}

export function previewBookmark(url) {
  return request('/api/bookmarks/preview', {
    method: 'POST',
    body: JSON.stringify({ url }),
  })
}
