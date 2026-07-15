class ApiError extends Error {
  constructor(message, status) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function request(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: options.body
      ? { 'Content-Type': 'application/json', ...options.headers }
      : options.headers,
  })

  if (response.status === 204) return null

  const contentType = response.headers.get('content-type') || ''
  const body = contentType.includes('application/json')
    ? await response.json()
    : { error: await response.text() }

  if (!response.ok) {
    throw new ApiError(body.error || '请求失败，请稍后重试', response.status)
  }
  return body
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

