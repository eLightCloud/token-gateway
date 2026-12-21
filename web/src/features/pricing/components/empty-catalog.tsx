import { Boxes, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'

export function EmptyCatalog(props: {
  onRefresh: () => void
  refreshing?: boolean
}) {
  const { t } = useTranslation()
  return (
    <EmptyState
      bordered
      icon={Boxes}
      title={t('No models available')}
      className='bg-card min-h-72'
      description={t(
        'The catalog is empty. Refresh to check for newly available models.'
      )}
      action={
        <Button
          variant='outline'
          disabled={props.refreshing}
          onClick={() => props.onRefresh()}
        >
          <RefreshCw data-icon='inline-start' aria-hidden />
          {props.refreshing ? t('Loading...') : t('Refresh')}
        </Button>
      }
    />
  )
}
