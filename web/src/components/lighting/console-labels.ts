import type { TFunction } from 'i18next'

export function consoleLabel(path: string, t: TFunction) {
  if (path.startsWith('/system-settings/')) return t('System Settings')
  switch (path.replace(/\/+$/, '')) {
    case '/dashboard/overview':
      return t('Operations overview')
    case '/dashboard/models':
    case '/dashboard/users':
    case '/dashboard/flow':
      return t('Request analytics')
    case '/models/metadata':
    case '/models/vendors':
    case '/models/deployments':
      return t('Models and suppliers')
    case '/usage-logs/task':
    case '/usage-logs/drawing':
    case '/usage-logs/common':
      return t('Usage Logs')
    case '/task-plugins':
      return t('Task plugins')
    case '/reconciliation':
      return t('Customer reconciliation')
    case '/reseller/agents':
      return t('Reseller administration')
    case '/wallet':
      return t('Personal wallet')
    case '/users':
      return t('Users and permissions')
    case '/channels':
      return t('Channels and request policies')
    case '/admin/organizations':
      return t('Organization management')
    default:
      return undefined
  }
}
