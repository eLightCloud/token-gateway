import type { InterfaceLanguageCode } from './languages'

// An explicit choice in this tab takes precedence on the next successful sign-in.
const key = 'portal.guest-language'
export function rememberGuestLanguage(language: InterfaceLanguageCode) {
  try {
    sessionStorage.setItem(key, language)
  } catch {
    // Storage may be disabled. The runtime language still works.
  }
}
export function takeGuestLanguage() {
  try {
    const language = sessionStorage.getItem(key)
    sessionStorage.removeItem(key)
    if (language === 'en' || language === 'zhCN') return language
  } catch {
    return undefined
  }
}
