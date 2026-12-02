/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { Button } from '@/components/ui/button'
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
import { handleServerError } from '@/lib/handle-server-error'

import {
  SettingsControlGroup,
  SettingsForm,
  SettingsSwitchField,
} from '../components/settings-form-layout'
import { SettingsSection } from '../components/settings-section'
import {
  operationsQueryKey,
  saveOrganizationDigest,
  type OrganizationDigestSettings,
} from './api'

export function OrganizationDigestForm(props: {
  settings: OrganizationDigestSettings
  mailReady: boolean
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const schema = z.object({
    enabled: z.boolean(),
    recipient: z
      .string()
      .trim()
      .email(t('Invalid administrator email address'))
      .max(254, t('Invalid administrator email address')),
    send_at: z
      .string()
      .regex(
        /^([01]\d|2[0-3]):[0-5]\d$/,
        t('Enter a send time in HH:mm format')
      ),
  })
  const form = useForm<OrganizationDigestSettings>({
    resolver: zodResolver(schema),
    defaultValues: props.settings,
  })
  const save = useMutation({
    mutationFn: saveOrganizationDigest,
    onSuccess: (settings) => {
      form.reset(settings)
      toast.success(t('Settings saved successfully'))
      void client.invalidateQueries({ queryKey: operationsQueryKey })
    },
    onError: (error) => handleServerError(error),
  })
  return (
    <SettingsSection title={t('Daily organization usage report')}>
      <Form {...form}>
        <SettingsForm
          noValidate
          onSubmit={form.handleSubmit((values) => save.mutate(values))}
        >
          <SettingsControlGroup>
            <FormField
              control={form.control}
              name='enabled'
              render={({ field }) => (
                <SettingsSwitchField
                  controlId='organization-digest-enabled'
                  checked={field.value}
                  onCheckedChange={field.onChange}
                  disabled={save.isPending}
                  label={t('Email the administrator daily')}
                  description={t(
                    'Show daily token usage, spending for today, this week and this month, and wallet balances by organization and member.'
                  )}
                />
              )}
            />
          </SettingsControlGroup>
          <FormField
            control={form.control}
            name='recipient'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Report recipient')}</FormLabel>
                <FormControl>
                  <Input
                    {...field}
                    type='email'
                    autoComplete='email'
                    disabled={save.isPending}
                  />
                </FormControl>
                <FormDescription>
                  {t('Sent from the saved SMTP or Microsoft 365 mailbox.')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='send_at'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Daily send time (Beijing time)')}</FormLabel>
                <FormControl>
                  <Input {...field} type='time' disabled={save.isPending} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          {!props.mailReady && (
            <p className='text-destructive text-sm' role='status'>
              {t(
                'Email delivery is unavailable. Check the saved email configuration.'
              )}
            </p>
          )}
          <div>
            <Button
              type='submit'
              disabled={save.isPending || !form.formState.isDirty}
            >
              {t('Save report settings')}
            </Button>
          </div>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
