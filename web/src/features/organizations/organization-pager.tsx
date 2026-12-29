import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

export function OrganizationPager(props: {
  label?: string
  page: number
  total: number
  pageSize: number
  onPageChange: (page: number) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const pageCount = Math.max(1, Math.ceil(props.total / props.pageSize))
  return (
    <nav
      aria-label={props.label ?? t('Page')}
      className='flex flex-wrap items-center justify-end gap-3 pt-3'
    >
      <span
        className='text-muted-foreground text-sm tabular-nums'
        aria-live='polite'
      >
        {t('Page {{current}} of {{total}}', {
          current: formatNumber(props.page, locale),
          total: formatNumber(pageCount, locale),
        })}
      </span>
      <Button
        variant='outline'
        size='sm'
        disabled={props.page <= 1}
        onClick={() => props.onPageChange(props.page - 1)}
      >
        {t('Previous page')}
      </Button>
      <Button
        variant='outline'
        size='sm'
        disabled={props.page >= pageCount}
        onClick={() => props.onPageChange(props.page + 1)}
      >
        {t('Next page')}
      </Button>
    </nav>
  )
}
