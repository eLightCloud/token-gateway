import { ArrowDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { activePublications, homeContact } from '@/lib/publications'

export function HomeSections() {
  const { t } = useTranslation()
  const { status } = useStatus()
  return (
    <>
      <a href='#tools'>{t('Tool setup')}</a>
      <a href='#test'>{t('Connection tests')}</a>
      <a href='#govern'>{t('Governance')}</a>
      <a href='#monitor'>{t('Usage monitoring')}</a>
      {activePublications(status).length > 0 && (
        <a href='#news'>{t('Product news')}</a>
      )}
      {homeContact(status?.home_contact) && (
        <a href='#contact'>{t('Contact us')}</a>
      )}
    </>
  )
}

export function HomeNavigation() {
  const { t, i18n } = useTranslation()
  const lang = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <>
      <div className='home-anchors' lang={lang}>
        <HomeSections />
      </div>
      <a className='gateway-start' lang={lang} href='#test'>
        {t('Start building')} <ArrowDown aria-hidden='true' size={16} />
      </a>
    </>
  )
}
