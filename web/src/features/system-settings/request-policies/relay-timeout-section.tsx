import { zodResolver } from '@hookform/resolvers/zod'
import { useQuery } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

import { FormNavigationGuard } from '../components/form-navigation-guard'
import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { getPolicyConfig, type PolicyConfig } from './api'
import { useSavePolicy } from './use-save-policy'

const maxSeconds = 86_400

function timeoutValues(options: PolicyConfig['options']) {
  return {
    total_seconds: Number(options['relay_timeout_setting.total_seconds']),
    response_header_seconds: Number(
      options['relay_timeout_setting.response_header_seconds']
    ),
    stream_idle_seconds: Number(
      options['relay_timeout_setting.stream_idle_seconds']
    ),
    disconnect_drain_seconds: Number(
      options['relay_timeout_setting.disconnect_drain_seconds']
    ),
  }
}

export function RelayTimeoutSection() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['request-policy'],
    queryFn: getPolicyConfig,
  })
  if (query.isPending) return <LoadingState />
  const values = query.data?.options && timeoutValues(query.data.options)
  if (!values || !Object.values(values).every(Number.isFinite)) {
    return (
      <ErrorState
        title={t('Failed to load settings')}
        onRetry={() => void query.refetch()}
      />
    )
  }
  return <RelayTimeoutEditor values={values} />
}

function RelayTimeoutEditor(props: {
  values: ReturnType<typeof timeoutValues>
}) {
  const { t } = useTranslation()
  const mutation = useSavePolicy()
  const zeroAllowed = t('Enter a whole number from 0 to 86,400.')
  const positive = t('Enter a whole number from 1 to 86,400.')
  const optionalLimit = z
    .int(zeroAllowed)
    .min(0, zeroAllowed)
    .max(maxSeconds, zeroAllowed)
  const requiredLimit = z
    .int(positive)
    .min(1, positive)
    .max(maxSeconds, positive)
  const schema = z.object({
    total_seconds: optionalLimit,
    response_header_seconds: optionalLimit,
    stream_idle_seconds: requiredLimit,
    disconnect_drain_seconds: requiredLimit,
  })
  const form = useForm({
    resolver: zodResolver(schema),
    values: props.values,
    resetOptions: { keepDirtyValues: true },
  })
  const { dirtyFields, isDirty } = form.formState
  const fields = [
    {
      name: 'total_seconds',
      label: t('Total request timeout (seconds)'),
      description: t(
        'Limits each upstream request, including reading the response. Set to 0 for no overall limit.'
      ),
      min: 0,
    },
    {
      name: 'response_header_seconds',
      label: t('Response header timeout (seconds)'),
      description: t(
        'How long to wait for upstream response headers after sending the request. Set to 0 for no header timeout.'
      ),
      min: 0,
    },
    {
      name: 'stream_idle_seconds',
      label: t('Stream idle timeout (seconds)'),
      description: t(
        'How long a stream can go without receiving data from the upstream provider.'
      ),
      min: 1,
    },
    {
      name: 'disconnect_drain_seconds',
      label: t('Usage wait after disconnect (seconds)'),
      description: t(
        'How long to wait for usage data from the upstream provider after a streaming client disconnects.'
      ),
      min: 1,
    },
  ] as const
  const submit = form.handleSubmit((values) => {
    const changes = Object.fromEntries(
      fields
        .filter(({ name }) => dirtyFields[name])
        .map(({ name }) => [
          `relay_timeout_setting.${name}`,
          String(values[name]),
        ])
    )
    if (Object.keys(changes).length === 0 || mutation.isPending) return
    mutation.mutate(changes, {
      onSuccess: (data) => form.reset(timeoutValues(data.options)),
    })
  })

  return (
    <SettingsSection title={t('Relay timeouts')}>
      <FormNavigationGuard when={isDirty} />
      <p className='text-muted-foreground text-sm'>
        {t(
          'Changes apply to new requests after saving. If a client retries, each request is billed separately based on usage.'
        )}
      </p>
      <Form {...form}>
        <SettingsForm noValidate onSubmit={submit}>
          <SettingsPageFormActions
            onSave={submit}
            isSaving={mutation.isPending}
            isSaveDisabled={!isDirty}
          />
          {fields.map((item) => (
            <FormField
              key={item.name}
              control={form.control}
              name={item.name}
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{item.label}</FormLabel>
                  <FormControl>
                    <Input
                      {...field}
                      type='number'
                      min={item.min}
                      max={maxSeconds}
                      step={1}
                      disabled={mutation.isPending}
                      onChange={(event) => {
                        const seconds = event.currentTarget.valueAsNumber
                        field.onChange(Number.isFinite(seconds) ? seconds : '')
                      }}
                    />
                  </FormControl>
                  <FormDescription>{item.description}</FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          ))}
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
