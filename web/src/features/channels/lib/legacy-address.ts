// Legacy URLs can include credentials. Keep their exact value on the server.
export function legacyAddressLabel(value?: string | null) {
  if (!value?.trim()) return ''
  try {
    const url = new URL(value)
    if (url.protocol !== 'https:' && url.protocol !== 'http:') return '••••'
    if (url.username || url.password || url.search || url.hash) {
      return `${url.origin}/…`
    }
    return value
  } catch {
    return '••••'
  }
}
