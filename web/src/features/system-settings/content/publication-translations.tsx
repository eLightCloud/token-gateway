import { useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import {
  FormField,
  FormItem,
  FormLabel,
  FormControl,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'

import type { Fields } from './publication-schema'

export function PublicationTranslations() {
  const { control } = useFormContext<Fields>()
  const { t } = useTranslation()
  const labels = {
    modelId: t('Related model ID'),
    titleEn: t('English title'),
    summaryEn: t('English summary'),
    contentEn: t('English content'),
    extraEn: t('English notes'),
    actionEn: t('English button text'),
  }
  return (
    <fieldset className='grid gap-4 sm:grid-cols-2'>
      <legend className='mb-2 font-medium'>
        {t('Model and English copy (optional)')}
      </legend>
      {(Object.keys(labels) as (keyof typeof labels)[]).map((name) => (
        <FormField
          key={name}
          name={name}
          control={control}
          render={({ field }) => (
            <FormItem className={name === 'contentEn' ? 'sm:col-span-2' : ''}>
              <FormLabel>{labels[name]}</FormLabel>
              <FormControl>
                {name === 'contentEn' ? (
                  <Textarea {...field} rows={3} />
                ) : (
                  <Input {...field} />
                )}
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
      ))}
    </fieldset>
  )
}
