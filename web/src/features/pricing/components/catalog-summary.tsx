import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { getCurrencyLabel } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { useSystemConfigStore } from '@/stores/system-config-store'

import type { PricingModel } from '../types'

export function CatalogSummary({ models }: { models: PricingModel[] }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const currency = useSystemConfigStore((state) => state.config.currency)
  const vendors = new Set(
    models.map((model) => model.vendor_name).filter(Boolean)
  )
  return (
    <p className='text-muted-foreground mt-1.5 text-sm'>
      {t('{{models}} models · {{vendors}} vendors · {{currency}}', {
        models: formatNumber(models.length, locale),
        vendors: formatNumber(vendors.size, locale),
        currency:
          currency.quotaDisplayType === 'TOKENS' ? 'USD' : getCurrencyLabel(),
      })}
    </p>
  )
}
