import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { channelsQueryKeys } from '@/features/channels/lib'
import { MODEL_CATALOG_QUERY_KEY } from '@/features/pricing/hooks/use-model-catalog'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

export type Address = { id: string; name: string; url: string }
export type Supplier = {
  id: string
  name: string
  alias: string
  console: string
  remark: string
  addresses: Address[]
}
export type Binding = { supplier: string; address: string }
export type DirectoryChannel = {
  id: number
  name: string
  enabled: boolean
  models: string[]
}
export type DirectoryModel = {
  id: string
  display_name: string
  description: string
  tags: string
  brand: string
  manufacturer: string
  icon: string
  region: 'domestic' | 'overseas' | 'unclassified'
  available: boolean
  hidden: boolean
  visitor: boolean
  sources: { channel: number; target: string; enabled: boolean }[]
}
export type Directory = {
  recommended?: string[]
  supply: {
    revision: string
    suppliers: Supplier[]
    bindings: Record<number, Binding>
  }
  catalog: {
    channels: DirectoryChannel[]
    models: Record<string, DirectoryModel>
    manufacturers: string[]
  }
  visibility: { domestic_only: boolean; discounted_only: boolean }
}
export const directoryKey = [...channelsQueryKeys.lists(), 'directory'] as const
export function useDirectory(enabled = true) {
  return useQuery({
    queryKey: directoryKey,
    enabled,
    queryFn: async () => {
      const { data } = await api.get<{ success: boolean; data: Directory }>(
        '/api/channel/directory'
      )
      const directory = requireServerSuccess(data).data
      if (!directory?.catalog || !directory?.supply) {
        throw new Error('Invalid directory response')
      }
      return directory
    },
    retry: false,
    staleTime: 15000,
  })
}
export function useDirectorySave<T>(
  submit: (input: T) => Promise<unknown>,
  close: () => void
) {
  const client = useQueryClient()
  const { t } = useTranslation()
  return useMutation({
    mutationFn: submit,
    onSuccess: async () => {
      await Promise.all(
        [
          channelsQueryKeys.all,
          MODEL_CATALOG_QUERY_KEY,
          ['vendors', 'catalog-regions'],
          ['system-options'],
        ].map((queryKey) => client.invalidateQueries({ queryKey }))
      )
      toast.success(t('Saved'))
      close()
    },
    onError: (error) => handleServerError(error),
  })
}
export function linkedSupplier(data: Directory, id: number) {
  return data.supply.suppliers.find(
    (s) => s.id === data.supply.bindings[id]?.supplier
  )
}
export function channelName(data: Directory, id: number) {
  return data.catalog.channels.find((c) => c.id === id)?.name || String(id)
}
