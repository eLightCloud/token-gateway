import { zodResolver } from '@hookform/resolvers/zod'
import { useQueryClient } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { useSecureVerification } from '@/features/auth/secure-verification'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { UpdateOptionResponse } from '../types'

export type ReportStorage = {
  region: string
  bucket: string
  prefix: string
  endpoint: string
  auth_mode: 'ecs' | 'access_key'
  credentials_configured: boolean
}

const credential = z
  .string()
  .trim()
  .regex(/^[!-~]{0,128}$/)
const storageSchema = z.object({
  region: z.string().trim(),
  endpoint: z.string().trim(),
  bucket: z.string().trim(),
  prefix: z.string().trim(),
  network: z.enum(['internal', 'public']),
  auth_mode: z.enum(['ecs', 'access_key']),
  access_key_id: credential,
  access_key_secret: credential,
})
export type StorageDraft = z.infer<typeof storageSchema>

export function reportEndpoint(
  region: string,
  network: StorageDraft['network'],
  bucket?: string
) {
  if (!region) return ''
  const suffix = network === 'internal' ? '-internal' : ''
  const prefix = bucket ? `${bucket}.` : ''
  return `https://${prefix}oss-${region}${suffix}.aliyuncs.com`
}

export function matchesReportEndpoint(
  region: string,
  network: StorageDraft['network'],
  bucket: string,
  endpoint: string
) {
  const input = endpoint.trim().toLowerCase().replace(/\/$/, '')
  const url = input.includes('://') ? input : `https://${input}`
  return (
    /^[a-z0-9]+(?:-[a-z0-9]+)+$/.test(region) &&
    !region.endsWith('-internal') &&
    (url === reportEndpoint(region, network) ||
      url === reportEndpoint(region, network, bucket))
  )
}

function sameDestination(
  initial: ReportStorage,
  draft: Pick<StorageDraft, 'region' | 'bucket' | 'prefix'>
) {
  return (
    initial.region === draft.region.trim() &&
    initial.bucket === draft.bucket.trim() &&
    initial.prefix === draft.prefix.trim()
  )
}

export function canKeepCredentials(
  initial: ReportStorage,
  draft: Pick<StorageDraft, 'region' | 'bucket' | 'prefix'>
) {
  return (
    initial.credentials_configured &&
    initial.auth_mode === 'access_key' &&
    sameDestination(initial, draft)
  )
}

export function useReportStorage(initial: ReportStorage) {
  const { t } = useTranslation()
  const verification = useSecureVerification()
  const queryClient = useQueryClient()
  const wasPublic =
    initial.region !== '' &&
    initial.endpoint === reportEndpoint(initial.region, 'public')
  const form = useForm<StorageDraft>({
    resolver: zodResolver(
      storageSchema.superRefine((draft, ctx) => {
        if (draft.region || draft.endpoint || draft.bucket || draft.prefix) {
          // Only accept a regional endpoint or this bucket's own virtual host.
          const { region, network, bucket, endpoint } = draft
          if (!matchesReportEndpoint(region, network, bucket, endpoint)) {
            ctx.addIssue({
              code: 'custom',
              path: ['endpoint'],
              message: 'invalid',
            })
          }
        }
        if (draft.auth_mode !== 'access_key') return
        if (
          !draft.access_key_id &&
          !draft.access_key_secret &&
          canKeepCredentials(initial, draft)
        ) {
          return
        }
        for (const key of ['access_key_id', 'access_key_secret'] as const) {
          if (!draft[key]) {
            ctx.addIssue({ code: 'custom', path: [key], message: 'required' })
          }
        }
      })
    ),
    defaultValues: {
      region: initial.region,
      endpoint: initial.endpoint,
      bucket: initial.bucket,
      prefix: initial.prefix,
      network: wasPublic ? 'public' : 'internal',
      auth_mode: initial.auth_mode,
      access_key_id: '',
      access_key_secret: '',
    },
  })
  // Never put credential-bearing requests or Axios errors in the mutation cache.
  async function save(values: object, draft: StorageDraft) {
    const { network, access_key_id, access_key_secret, ...destination } = draft
    const oss = {
      ...destination,
      endpoint: reportEndpoint(draft.region, network),
      auth_mode: draft.region ? draft.auth_mode : undefined,
      ...(draft.auth_mode === 'access_key' && access_key_id
        ? { access_key_id, access_key_secret }
        : {}),
    }
    try {
      let proof: string | undefined
      if (
        wasPublic ||
        network === 'public' ||
        (initial.bucket && !sameDestination(initial, draft))
      ) {
        const result = await verification.requestVerification({
          scope: 'failure.report.settings.write',
        })
        if (!result) return false
        proof = result.proof_token
      }
      const response = await api.put<UpdateOptionResponse>(
        '/api/option/',
        {
          key: 'failure_report_setting.archive',
          value: JSON.stringify({ ...values, oss }),
        },
        proof ? { headers: { 'X-Security-Proof': proof } } : undefined
      )
      requireServerSuccess(response.data)
      // reset releases isSubmitting, so keep both save actions locked until refresh.
      await queryClient.invalidateQueries({ queryKey: ['system-options'] })
      form.reset({
        ...draft,
        endpoint: oss.endpoint,
        access_key_id: '',
        access_key_secret: '',
      })
      toast.success(t('Setting updated successfully'))
      return true
    } catch (error) {
      handleServerError(error, t('Failed to update setting'))
      return false
    }
  }
  return { form, save, dialogProps: verification.dialogProps }
}
