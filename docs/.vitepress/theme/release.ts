export const REPO = 'anas1412/ytmgo'
const CACHE_KEY = 'ytmgo:release'

export function cachedVersion(): string | null {
  try {
    const { version } = JSON.parse(localStorage.getItem(CACHE_KEY) ?? '{}')
    return typeof version === 'string' ? version : null
  } catch {
    return null
  }
}

export async function fetchVersion(): Promise<string | null> {
  const res = await fetch(`https://api.github.com/repos/${REPO}/releases/latest`)
  if (!res.ok) return null
  const { tag_name } = await res.json()
  if (typeof tag_name !== 'string') return null
  try {
    localStorage.setItem(CACHE_KEY, JSON.stringify({ at: Date.now(), version: tag_name }))
  } catch {
  }
  return tag_name
}
