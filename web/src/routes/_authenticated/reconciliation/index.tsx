import { createFileRoute, redirect } from '@tanstack/react-router'
import { z } from 'zod'

import { Reconciliation } from '@/features/reconciliation'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

const searchSchema = z.object({
  start: z.number().int().nonnegative().optional().catch(undefined),
  end: z.number().int().positive().optional().catch(undefined),
  customerId: z.number().int().positive().optional().catch(undefined),
  agentId: z.number().int().positive().optional().catch(undefined),
  customerTab: z
    .enum(['wallet', 'expenses', 'history'])
    .optional()
    .catch(undefined),
  historyPage: z.number().int().min(1).max(2000).optional().catch(undefined),
  view: z.enum(['logs', 'customer-detail']).optional().catch(undefined),
  perspective: z
    .enum(['customer', 'upstream', 'api_address'])
    .optional()
    .catch(undefined),
  dimension: z
    .enum([
      'user',
      'user_model',
      'user_channel',
      'channel',
      'channel_model',
      'upstream_channel',
      'upstream_channel_model',
    ])
    .optional()
    .catch(undefined),
  billType: z.enum(['consume', 'refund']).optional().catch(undefined),
  organizationId: z.number().int().positive().optional().catch(undefined),
  modelName: z.string().optional().catch(undefined),
  channelId: z.number().int().nonnegative().optional().catch(undefined),
  // Recognize saved links to the retired source views and redirect them below.
  channelSource: z.enum(['tests', 'calls']).optional().catch(undefined),
  channelVersion: z.string().max(100).optional().catch(undefined),
  channelTab: z
    .enum(['groups', 'entries', 'history'])
    .optional()
    .catch(undefined),
  requestId: z.string().optional().catch(undefined),
  page: z.number().int().positive().optional().catch(undefined),
})

export function beforeLoadReconciliation({
  search,
}: {
  search: z.infer<typeof searchSchema>
}) {
  const { auth } = useAuthStore.getState()
  if (auth.user?.role !== ROLE.SUPER_ADMIN) throw redirect({ to: '/403' })
  if (
    search.perspective === 'api_address' ||
    (search.perspective === 'upstream' && search.channelSource)
  ) {
    throw redirect({
      to: '/reconciliation',
      search: {
        perspective: 'upstream',
        start: search.start,
        end: search.end,
        channelId: search.channelId,
        channelTab: search.channelTab,
        customerId: search.customerId,
      },
      replace: true,
    })
  }
}

export const Route = createFileRoute('/_authenticated/reconciliation/')({
  beforeLoad: beforeLoadReconciliation,
  validateSearch: searchSchema,
  component: Reconciliation,
})
