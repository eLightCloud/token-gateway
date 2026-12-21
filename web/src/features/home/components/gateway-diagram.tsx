import { ArrowRight, Cloud, LayoutGrid, Orbit } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { DEFAULT_LOGO } from '@/lib/constants'

export function GatewayDiagram(props: { address: string }) {
  const { t } = useTranslation()
  return (
    <div
      className='home-gateway'
      role='group'
      aria-label={t('Unified request path')}
    >
      <div className='home-gateway-top'>
        <div className='home-gateway-product'>
          <img className='lighting-mark' src={DEFAULT_LOGO} alt='' />
          <div>
            <small>Lighting gateway</small>
            <strong>{t('Unified request path')}</strong>
          </div>
        </div>
        <span className='home-live'>{t('API compatible')}</span>
      </div>
      <div className='home-gateway-body'>
        <div className='home-flow-nodes'>
          <div className='home-node'>
            <span className='home-node-icon'>
              <LayoutGrid />
            </span>
            <small>Application</small>
            <strong>{t('Enterprise application')}</strong>
            <p>{t('Unified SDK · API Key')}</p>
          </div>
          <div className='home-flow-arrow'>
            <ArrowRight />
            <span>{t('Request')}</span>
          </div>
          <div className='home-node home-node-primary'>
            <span className='home-node-icon'>
              <Orbit />
            </span>
            <small>Control plane</small>
            <strong>Lighting</strong>
            <div className='home-route-tags'>
              <span>{t('Authentication')}</span>
              <span>{t('Route')}</span>
              <span>{t('Metering')}</span>
            </div>
          </div>
          <div className='home-flow-arrow'>
            <ArrowRight />
            <span>{t('Route')}</span>
          </div>
          <div className='home-node'>
            <span className='home-node-icon'>
              <Cloud />
            </span>
            <small>Providers</small>
            <strong>{t('Model channels')}</strong>
            <p>{t('Priority · Retry · Failover')}</p>
          </div>
        </div>
        <div className='home-endpoint'>
          <span>OpenAI-compatible endpoint</span>
          <code>POST /v1/chat/completions</code>
          <div className='home-endpoint-meta'>
            <span>{props.address}</span>
            <strong>{t('Unified usage and result tracking')}</strong>
          </div>
        </div>
      </div>
    </div>
  )
}
