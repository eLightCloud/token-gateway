import { useEffect, useState } from 'react'
import { useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { DateTimePicker } from '@/components/datetime-picker'
import { Button } from '@/components/ui/button'
import {
  FormField,
  FormItem,
  FormLabel,
  FormControl,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { categories } from '@/lib/publications'

import { SettingsSwitchField } from '../components/settings-form-layout'
import { useUpdateOption } from '../hooks/use-update-option'
import type { Fields } from './publication-schema'

export function PublicationFields() {
  const { t } = useTranslation()
  const { control } = useFormContext<Fields>()
  const labels = {
    product: t('Product update'),
    model: t('New model'),
    campaign: t('Promotion'),
    maintenance: t('Maintenance notice'),
  }
  const texts = {
    title: t('Announcement title'),
    summary: t('Homepage summary'),
    cover: t('Cover image URL'),
    action: t('Button text'),
    link: t('Button URL'),
  }
  const flags = {
    featured: t('Featured on homepage'),
    pinned: t('Pinned'),
    popup: t('Popup reminder'),
  }
  return (
    <fieldset className='grid gap-4 sm:grid-cols-2'>
      <legend className='mb-2 font-medium'>{t('Homepage publishing')}</legend>
      <FormField
        control={control}
        name='category'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Category')}</FormLabel>
            <FormControl>
              <NativeSelect {...field}>
                {categories.map((c) => (
                  <NativeSelectOption key={c} value={c}>
                    {labels[c]}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </FormControl>
          </FormItem>
        )}
      />
      <FormField
        control={control}
        name='expiresAt'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Expires at (optional)')}</FormLabel>
            <FormControl>
              <DateTimePicker
                value={field.value ? new Date(field.value) : undefined}
                onChange={(date) => field.onChange(date?.toISOString() ?? '')}
                placeholder={t('Never expires')}
              />
            </FormControl>
            {field.value && (
              <Button
                type='button'
                variant='ghost'
                size='sm'
                onClick={() => field.onChange('')}
              >
                {t('Clear')}
              </Button>
            )}
            <FormMessage />
          </FormItem>
        )}
      />
      {(Object.keys(texts) as (keyof typeof texts)[]).map((name) => (
        <FormField
          key={name}
          name={name}
          control={control}
          render={({ field }) => (
            <FormItem className={name === 'summary' ? 'sm:col-span-2' : ''}>
              <FormLabel>{texts[name]}</FormLabel>
              <FormControl>
                <Input
                  {...field}
                  maxLength={
                    {
                      title: 100,
                      summary: 240,
                      action: 40,
                      cover: 2048,
                      link: 2048,
                    }[name]
                  }
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
      ))}
      <div className='flex flex-wrap gap-4 sm:col-span-2'>
        {(Object.keys(flags) as (keyof typeof flags)[]).map((name) => (
          <FormField
            key={name}
            name={name}
            control={control}
            render={({ field }) => (
              <SettingsSwitchField
                controlId={`publish-${name}`}
                label={flags[name]}
                checked={field.value}
                onCheckedChange={field.onChange}
              />
            )}
          />
        ))}
      </div>
      <p className='text-muted-foreground text-sm sm:col-span-2'>
        {t(
          'Featured posts appear in the banner and highlights. Popup announcements open automatically on the homepage and dashboard. Use HTTPS or a site path for links.'
        )}
      </p>
    </fieldset>
  )
}

export function HomeContactSection({ value }: { value: string }) {
  const { t } = useTranslation()
  const update = useUpdateOption()
  const [telegram, setTelegram] = useState('')
  const [email, setEmail] = useState('')
  useEffect(() => {
    try {
      const data = JSON.parse(value || '{}')
      setTelegram(data?.telegram || '')
      setEmail(data?.email || '')
    } catch {
      setTelegram('')
      setEmail('')
    }
  }, [value])
  return (
    <section className='mt-8 space-y-4 border-t pt-6'>
      <h3 className='font-semibold'>{t('Homepage contact details')}</h3>
      <form
        className='grid gap-4 sm:grid-cols-2'
        onSubmit={(e) => {
          e.preventDefault()
          update.mutate({
            key: 'console_setting.home_contact',
            value: JSON.stringify({
              telegram: telegram.trim().replace(/^@/, ''),
              email: email.trim(),
            }),
          })
        }}
      >
        <label>
          Telegram
          <Input
            value={telegram}
            placeholder='@username'
            pattern='@?[A-Za-z0-9_]+'
            maxLength={33}
            onChange={(e) => setTelegram(e.target.value)}
          />
        </label>
        <label>
          {t('Contact email')}
          <Input
            type='email'
            value={email}
            maxLength={254}
            onChange={(e) => setEmail(e.target.value)}
          />
        </label>
        <p className='text-muted-foreground text-sm'>
          {t('Only filled fields appear on the public homepage.')}
        </p>
        <Button
          className='justify-self-end'
          disabled={update.isPending}
          type='submit'
        >
          {t('Save contact details')}
        </Button>
      </form>
    </section>
  )
}
