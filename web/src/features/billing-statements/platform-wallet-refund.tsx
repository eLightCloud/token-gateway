import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  SecureVerificationDialog,
  useSecureVerification,
} from '@/features/auth/secure-verification'
import { formatTimestampInBeijingTime } from '@/features/organizations/beijing-time'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { billingDailyPilotReportKey } from './query-keys'

const endpoint = '/api/reconciliation/transactions/wallet-refund'
const draftSchema = z.object({
  request: z.string().trim().min(1).max(64),
  number: z
    .string()
    .trim()
    .toUpperCase()
    .regex(/^[A-Z0-9][A-Z0-9._-]{0,63}$/),
  remaining: z
    .string()
    .regex(/^\d+$/)
    .transform(Number)
    .pipe(z.number().int().min(0).max(2147483647)),
  effective: z.string().regex(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2})?$/),
})
type Draft = z.input<typeof draftSchema>
type Amounts = {
  request_id: string
  refund_number: string
  remaining_base: number
  effective_at: number
  request_version: number
}
type Quote = Amounts & {
  customer_id: number
  previous_base: number
  refund_quota: number
  approved_at?: number
}
type APIResponse<T> = { success: boolean; data: T; message?: string }

export function PlatformWalletRefund(props: { onApproved: () => void }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const form = useForm<Draft>()
  const verification = useSecureVerification()
  const [open, setOpen] = useState(false)
  const [confirm, setConfirm] = useState<Quote>()
  const [verifying, setVerifying] = useState(false)

  const quote = useMutation({
    mutationFn: async (input: Amounts) => {
      const response = await api.post<APIResponse<Quote>>(
        `${endpoint}/quote`,
        input,
        { skipBusinessError: true }
      )
      return requireServerSuccess(response.data).data
    },
    onSuccess: setConfirm,
    onError: (error) => handleServerError(error),
  })
  const busy = quote.isPending || verifying || Boolean(confirm)

  function preview(draft: Draft) {
    const parsed = draftSchema.safeParse(draft)
    if (!parsed.success) {
      toast.error(
        t(
          'Check the request ID, refund number, remaining base quota and effective time.'
        )
      )
      return
    }
    const effective = Date.parse(`${parsed.data.effective}+08:00`) / 1000
    if (
      !Number.isInteger(effective) ||
      effective <= 0 ||
      effective > Date.now() / 1000
    ) {
      toast.error(t('Select an effective time through now.'))
      return
    }
    quote.mutate({
      request_id: parsed.data.request,
      refund_number: parsed.data.number,
      remaining_base: parsed.data.remaining,
      effective_at: effective,
      request_version: 0,
    })
  }

  async function approve() {
    if (!confirm || verifying) return
    const context: Amounts = {
      request_id: confirm.request_id,
      refund_number: confirm.refund_number,
      remaining_base: confirm.remaining_base,
      effective_at: confirm.effective_at,
      request_version: confirm.request_version,
    }
    setConfirm(undefined)
    setVerifying(true)
    try {
      const proof = await verification.requestVerification({
        scope: 'billing.wallet_refund.approve',
        context,
        title: t('Verify to approve wallet refund'),
        description: t(
          'Confirm your identity to post this specific wallet refund.'
        ),
      })
      if (!proof) return
      const response = await api.post<APIResponse<{ log_pending: boolean }>>(
        `${endpoint}/approve`,
        context,
        {
          headers: { 'X-Security-Proof': proof.proof_token },
          singleUseAuthorization: true,
          skipBusinessError: true,
        }
      )
      const result = requireServerSuccess(response.data).data
      toast.success(
        result.log_pending
          ? t('Wallet refund posted. The billing log is still being delivered.')
          : t('Wallet refund posted.')
      )
      props.onApproved()
      void queryClient.invalidateQueries({
        queryKey: billingDailyPilotReportKey,
      })
    } catch (error) {
      handleServerError(error)
    } finally {
      setVerifying(false)
    }
  }

  return (
    <>
      <Button type='button' variant='outline' onClick={() => setOpen(!open)}>
        {t('Wallet refund approval')}
      </Button>
      {open ? (
        <form
          onSubmit={form.handleSubmit(preview)}
          className='flex flex-wrap items-end gap-3 rounded-lg border p-3'
        >
          <label className='grid gap-1 text-sm'>
            {t('Original Request ID')}
            <Input
              {...form.register('request')}
              required
              maxLength={64}
              disabled={busy}
            />
          </label>
          <label className='grid gap-1 text-sm'>
            {t('Refund number')}
            <Input
              {...form.register('number')}
              required
              maxLength={64}
              disabled={busy}
            />
          </label>
          <label className='grid gap-1 text-sm'>
            {t('Remaining base quota')}
            <Input
              {...form.register('remaining')}
              required
              type='number'
              min={0}
              max={2147483647}
              step={1}
              disabled={busy}
            />
          </label>
          <label className='grid gap-1 text-sm'>
            {t('Effective time (Beijing time)')}
            <Input
              {...form.register('effective')}
              required
              type='datetime-local'
              step={1}
              disabled={busy}
            />
          </label>
          <Button type='submit' disabled={busy}>
            {t('Preview wallet refund')}
          </Button>
        </form>
      ) : null}
      {confirm ? (
        <ConfirmDialog
          open
          onOpenChange={(next) => {
            if (!next) setConfirm(undefined)
          }}
          title={
            confirm.approved_at
              ? t('Wallet refund already posted')
              : t('Confirm wallet refund')
          }
          desc={t(
            'This approval credits the agent customer wallet. Procurement and token allowance follow the original settlement.'
          )}
          confirmText={
            confirm.approved_at ? t('Close') : t('Approve wallet refund')
          }
          handleConfirm={() => {
            if (confirm.approved_at) setConfirm(undefined)
            else void approve()
          }}
        >
          <dl className='grid grid-cols-2 gap-2 text-sm'>
            <dt>{t('Original Request ID')}</dt>
            <dd className='break-all'>{confirm.request_id}</dd>
            <dt>{t('Refund number')}</dt>
            <dd className='break-all'>{confirm.refund_number}</dd>
            <dt>{t('Customer ID')}</dt>
            <dd>{confirm.customer_id}</dd>
            <dt>{t('Original base quota before this refund')}</dt>
            <dd>{formatNumber(confirm.previous_base, locale)}</dd>
            <dt>{t('Remaining base quota')}</dt>
            <dd>{formatNumber(confirm.remaining_base, locale)}</dd>
            <dt>{t('Wallet refund amount')}</dt>
            <dd>{formatNumber(confirm.refund_quota, locale)}</dd>
            <dt>{t('Effective time (Beijing time)')}</dt>
            <dd>{formatTimestampInBeijingTime(confirm.effective_at)}</dd>
          </dl>
        </ConfirmDialog>
      ) : null}
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}
