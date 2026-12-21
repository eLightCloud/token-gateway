import { CircleCheck, Zap } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DetailSheet } from '@/components/lighting/detail-sheet'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { formatNumber, formatTimestampToDate } from '@/lib/format'

import {
  formatResponseTime,
  getChannelStatusBadge,
  getChannelTypeLabel,
  parseModelsList,
} from '../lib/channel-utils'
import { extractMappingSourceModels } from '../lib/model-mapping-validation'
import type { Channel } from '../types'
import { useChannels } from './channels-provider'

export function ChannelDetailSheet({ channel }: { channel: Channel }) {
  const { t } = useTranslation()
  const { setCurrentRow, setOpen } = useChannels()
  const [visible, setVisible] = useState(false)
  const status = getChannelStatusBadge(channel.status)
  const models = visible ? [...new Set(parseModelsList(channel.models))] : []
  const mappedModels = visible
    ? extractMappingSourceModels(channel.model_mapping ?? '')
    : []
  function openChannelAction(action: 'test-channel' | 'update-channel') {
    setVisible(false)
    setCurrentRow(channel)
    setOpen(action)
  }
  return (
    <DetailSheet
      open={visible}
      onOpenChange={setVisible}
      category={t('Channel details')}
      title={channel.name}
      trigger={
        <Button
          variant='link'
          className='h-auto min-w-0 justify-start p-0 text-start'
          title={channel.name}
          onClick={(event) => event.stopPropagation()}
        >
          <span className='truncate'>{channel.name}</span>
        </Button>
      }
      footer={
        <>
          <Button
            variant='outline'
            onClick={() => openChannelAction('test-channel')}
          >
            <Zap aria-hidden='true' />
            {t('Test Connection')}
          </Button>
          <Button onClick={() => openChannelAction('update-channel')}>
            {t('Edit Channel')}
          </Button>
        </>
      }
    >
      <dl className='lighting-detail-list'>
        <div>
          <dt>{t('Status')}</dt>
          <dd>
            <StatusBadge
              variant={status.variant}
              icon={status.variant === 'success' ? CircleCheck : undefined}
              label={t(status.label)}
              copyable={false}
            />
          </dd>
        </div>
        <div>
          <dt>{t('Channel ID')}</dt>
          <dd>{channel.id}</dd>
        </div>
        <div>
          <dt>{t('Channel Type')}</dt>
          <dd>{t(getChannelTypeLabel(channel.type))}</dd>
        </div>
        <div>
          <dt>{t('Group')}</dt>
          <dd>{channel.group}</dd>
        </div>
        <div>
          <dt>{t('Configured models')}</dt>
          <dd>{formatNumber(models.length)}</dd>
        </div>
        <div>
          <dt>{t('Model Mapping')}</dt>
          <dd>{formatNumber(mappedModels.length)}</dd>
        </div>
        {channel.auto_ban != null && (
          <div>
            <dt>{t('Auto-disable channel')}</dt>
            <dd>{channel.auto_ban === 1 ? t('Enabled') : t('Disabled')}</dd>
          </div>
        )}
        <div>
          <dt>
            {t('Priority')} / {t('Weight')}
          </dt>
          <dd>
            {channel.priority ?? 0} / {channel.weight ?? 0}
          </dd>
        </div>
        <div>
          <dt>{t('Last test latency')}</dt>
          <dd>
            {formatResponseTime(
              channel.test_time ? channel.response_time : 0,
              t
            )}
          </dd>
        </div>
        <div>
          <dt>{t('Last test time')}</dt>
          <dd>
            {channel.test_time
              ? formatTimestampToDate(channel.test_time)
              : t('Not tested')}
          </dd>
        </div>
      </dl>
      {models.length > 0 && (
        <section>
          <h3>{t('Model List')}</h3>
          <ul className='mt-2 rounded-md bg-slate-900 px-3 py-2 font-mono text-xs leading-5 text-slate-50'>
            {models.map((name) => (
              <li key={name} className='wrap-anywhere'>
                {name}
              </li>
            ))}
          </ul>
        </section>
      )}
    </DetailSheet>
  )
}
