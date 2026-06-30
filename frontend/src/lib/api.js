export async function initUpload(filename, size, mimeType) {
  const res = await fetch('/api/upload/init', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ filename, size, mime_type: mimeType }),
  })
  if (!res.ok) {
    const text = await res.text()
    throw new Error(text || `init failed: ${res.status}`)
  }
  return res.json()
}

export async function uploadChunk(sessionId, index, blob, onProgress) {
  const form = new FormData()
  form.append('session_id', sessionId)
  form.append('index', String(index))
  form.append('data', blob, `chunk-${index}`)

  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', '/api/upload/chunk', true)
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && onProgress) {
        onProgress(e.loaded / e.total)
      }
    }
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        resolve(JSON.parse(xhr.responseText))
      } else {
        reject(new Error(xhr.responseText || `chunk ${index} failed: ${xhr.status}`))
      }
    }
    xhr.onerror = () => reject(new Error(`chunk ${index} network error`))
    xhr.send(form)
  })
}

export async function finalizeUpload(sessionId) {
  const res = await fetch('/api/upload/finalize', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ session_id: sessionId }),
  })
  if (!res.ok) {
    const text = await res.text()
    throw new Error(text || `finalize failed: ${res.status}`)
  }
  return res.json()
}

export async function getFileInfo(id) {
  const res = await fetch(`/api/files/${id}`)
  if (!res.ok) {
    const text = await res.text()
    throw new Error(text || `info failed: ${res.status}`)
  }
  return res.json()
}

export function formatBytes(n) {
  if (n === 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log10(n) / 3)
  const value = n / Math.pow(1000, i)
  return `${value.toFixed(2)} ${units[i]}`
}

export function timeLeft(expiresAt) {
  const diff = new Date(expiresAt) - new Date()
  if (diff <= 0) return 'expired'
  const hours = Math.floor(diff / 3600000)
  const minutes = Math.floor((diff % 3600000) / 60000)
  return `${hours}h ${minutes}m`
}
