import { Info, ShieldCheck, TriangleAlert, KeyRound } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertTitle, AlertDescription } from '@/components/ui/alert'

type ListArea =
  | 'channels'
  | 'users'
  | 'keys'
  | 'organizations'
  | 'audit'
  | 'invoice'
  | 'plugins'

export function ListContext({ area }: { area: ListArea }) {
  const { t } = useTranslation()
  const contexts = {
    channels: {
      icon: TriangleAlert,
      title: t('Channel routing'),
      text: t(
        'Check channel status, priority and weight before changing routing. Recorded usage may differ from upstream costs.'
      ),
    },
    users: {
      icon: ShieldCheck,
      title: t('Permissions are enforced by the server'),
      text: t(
        'Review the account role and group before changing administrative access.'
      ),
    },
    keys: {
      icon: KeyRound,
      title: t('Keep your API keys private'),
      text: t(
        'Use API keys for model requests. Manage personal access tokens separately under Security and Access.'
      ),
    },
    organizations: {
      icon: Info,
      title: t('Organization membership, usage and billing'),
      text: t(
        'Open an organization to review members, attributed requests and billing snapshots.'
      ),
    },
    invoice: {
      icon: Info,
      title: t('Organization statements are usage snapshots'),
      text: t(
        'This report shows recorded usage for the selected period. It is not a tax invoice.'
      ),
    },
    audit: {
      icon: ShieldCheck,
      title: t('Audit logs and API usage are searched separately'),
      text: t(
        'Review account and administrative activity here. Look up individual model requests in Usage Logs.'
      ),
    },
    plugins: {
      icon: Info,
      title: t('Task plugins and request processing'),
      text: t(
        'Manage asynchronous task extensions here. Configure request rules separately in Request processing.'
      ),
    },
  }
  const { icon: Icon, title, text } = contexts[area]
  return (
    <Alert
      className='console-notice'
      data-tone={area === 'users' || area === 'channels' ? 'warning' : 'info'}
      role='note'
    >
      <Icon aria-hidden />
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription>{text}</AlertDescription>
    </Alert>
  )
}
