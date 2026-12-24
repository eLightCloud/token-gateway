import { useTranslation } from 'react-i18next'

import { StatusBadge, type StatusVariant } from '@/components/status-badge'
import { Badge } from '@/components/ui/badge'

import type { getLogTypeConfig } from '../lib/utils'

export function LogTypeBadges(props: {
  config: ReturnType<typeof getLogTypeConfig>
  className?: string
  showDot?: boolean
}) {
  const { t } = useTranslation()
  const status = (
    <StatusBadge
      label={t(props.config.label)}
      variant={props.config.color as StatusVariant}
      size='sm'
      copyable={false}
      showDot={props.showDot}
      className={props.className}
    />
  )
  if (!props.config.channelTest) return status

  return (
    <span className='inline-flex min-w-0 flex-wrap items-center gap-1'>
      {status}
      <Badge variant='outline' className='border-primary/30 bg-primary/10'>
        {t('Channel test')}
      </Badge>
    </span>
  )
}
