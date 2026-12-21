import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ArrowRight, ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { getChannels } from '@/features/channels/api'
import {
  formatResponseTime,
  getChannelStatusBadge,
} from '@/features/channels/lib/channel-utils'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

export function ChannelHealth() {
  const { t } = useTranslation()
  const owner = useAuthStore((s) => s.auth.user?.id)
  const channels = useQuery({
    queryKey: ['dashboard', 'channel-health', owner],
    queryFn: async () => {
      const result = requireServerSuccess(
        await getChannels({
          p: 1,
          page_size: 6,
          sort_by: 'test_time',
          sort_order: 'desc',
        })
      )
      // Cache only the columns displayed by this panel.
      return (result.data?.items ?? []).map(
        ({ id, name, status, test_time, response_time }) => ({
          id,
          name,
          status,
          test_time,
          response_time,
        })
      )
    },
    staleTime: 60000,
    retry: false,
  })
  return (
    <section className='ops-channels'>
      <header>
        <h2>{t('Channel health')}</h2>
        <p>{t('Channel status and last test latency')}</p>
      </header>
      {channels.isLoading && <LoadingState />}
      {channels.isError && (
        <ErrorState
          title={t('Could not load channels')}
          onRetry={() => void channels.refetch()}
        />
      )}
      {channels.isSuccess && channels.data.length === 0 && (
        <EmptyState title={t('No channels found')} />
      )}
      <div className='ops-channel-list'>
        {channels.data?.map((channel) => {
          const badge = getChannelStatusBadge(channel.status)
          return (
            <Link
              key={channel.id}
              to='/channels'
              search={{ filter: channel.name }}
              data-tone={badge.variant}
            >
              <div>
                <strong>{channel.name}</strong>
                <span>{t(badge.label)}</span>
              </div>
              <span>
                {formatResponseTime(
                  channel.test_time ? channel.response_time : 0,
                  t
                )}
              </span>
              <ChevronRight size={14} aria-hidden />
            </Link>
          )
        })}
      </div>
      <footer>
        <Link to='/channels'>
          {t('Manage all channels')} <ArrowRight size={14} aria-hidden />
        </Link>
      </footer>
    </section>
  )
}
