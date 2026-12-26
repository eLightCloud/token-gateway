import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CodeBlockFrame } from '@/components/ai-elements/code-block'
import { CopyButton } from '@/components/copy-button'
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/components/ui/tabs'
import { useStatus } from '@/hooks/use-status'

import { catalogEndpoints, catalogSample } from '../lib/catalog-api'
import type { PricingData, PricingModel } from '../types'
import { CatalogConnectionLinks } from './catalog-connection-links'

export function CatalogApi({
  model,
  endpointMap,
  initialEndpoint,
}: {
  model: PricingModel
  endpointMap: PricingData['supported_endpoint']
  initialEndpoint?: string
}) {
  const { t } = useTranslation()
  const { status, loading } = useStatus()
  const endpoints = catalogEndpoints(model, endpointMap)
  const [index, setIndex] = useState(() =>
    Math.max(
      0,
      endpoints.findIndex((e) => e.type === initialEndpoint)
    )
  )
  const hints = {
    cURL: t('Set LIGHTING_API_KEY locally, then run in Bash or zsh.'),
    'Python 3': t(
      'Save as lighting.py and run python3 lighting.py. Enter your key when prompted. No packages required.'
    ),
    'Node.js': t(
      'Set LIGHTING_API_KEY locally. Save as lighting.mjs and run node lighting.mjs with Node.js 18+.'
    ),
    PowerShell: t('Paste into PowerShell and enter your key when prompted.'),
  }
  const [language, setLanguage] = useState<keyof typeof hints>('cURL')
  if (loading) return <p role='status'>{t('Loading...')}</p>
  if (!endpoints.length) {
    return (
      <p>
        {model.catalog_endpoint_display?.status === 'disabled'
          ? t('Disabled globally')
          : t('Not available')}
      </p>
    )
  }
  const root =
    (typeof status?.server_address === 'string' && status.server_address) ||
    window.location.origin
  const samples = endpoints.map((e) => catalogSample(root, model.model_name, e))
  const selected = samples[index] ? index : samples.findIndex(Boolean)
  const sample = samples[selected]
  const extra = endpoints.filter((_, i) => !samples[i])
  return (
    <div className='space-y-4 text-sm'>
      <CatalogConnectionLinks model={model} />
      {sample && (
        <Tabs
          value={String(selected)}
          onValueChange={(value) => setIndex(Number(value))}
        >
          <TabsList className='h-auto max-w-full flex-wrap justify-start'>
            {endpoints.map(
              (e, i) =>
                samples[i] && (
                  <TabsTrigger
                    key={e.path + e.type}
                    value={String(i)}
                    className='h-8 max-w-full wrap-anywhere whitespace-normal'
                  >
                    {e.label}
                  </TabsTrigger>
                )
            )}
          </TabsList>
        </Tabs>
      )}
      {!sample ? (
        <p className='text-muted-foreground'>
          {t(
            'No runnable example is available for this endpoint or gateway address.'
          )}
        </p>
      ) : (
        <>
          <div className='bg-muted flex items-center gap-3 rounded-lg px-3 py-1'>
            <strong className='text-emerald-700'>POST</strong>
            <code className='min-w-0 flex-1 wrap-anywhere'>{sample.url}</code>
            <CopyButton tooltip={t('Copy URL')} value={sample.url} />
          </div>
          <Tabs
            value={language}
            onValueChange={(value) => setLanguage(value as keyof typeof hints)}
            className='min-w-0 gap-0 overflow-hidden rounded-xl border'
          >
            <div className='flex flex-wrap items-center justify-between gap-1 p-2'>
              <TabsList variant='line' className='h-auto flex-wrap'>
                {Object.keys(hints).map((name) => (
                  <TabsTrigger key={name} className='h-8 px-2' value={name}>
                    {name}
                  </TabsTrigger>
                ))}
              </TabsList>
              <CopyButton
                size='sm'
                tooltip={t('Copy code')}
                value={sample.samples[language]}
              >
                {t('Copy code')}
              </CopyButton>
            </div>
            <TabsContent value={language}>
              <CodeBlockFrame
                className='my-0 rounded-none border-0'
                bodyClassName='max-h-96 bg-[#10213e]'
              >
                <pre
                  className='p-4 text-xs leading-6 text-blue-50'
                  tabIndex={0}
                >
                  <code>{sample.samples[language]}</code>
                </pre>
              </CodeBlockFrame>
            </TabsContent>
          </Tabs>
          <p>{hints[language]}</p>
          <p className='text-muted-foreground'>
            {t(
              'Check the gateway address before running. API calls may incur charges.'
            )}{' '}
            <a
              href='/keys'
              target='_blank'
              rel='noopener noreferrer'
              className='text-primary'
            >
              {t('Get API key')} ↗
            </a>
          </p>
          <div className='rounded-xl border border-emerald-200 bg-emerald-50 p-4 text-emerald-900'>
            <strong>{t('Expected response field')}</strong>
            <code className='mt-2 block wrap-anywhere'>{sample.field}</code>
          </div>
          <details>
            <summary className='cursor-pointer'>
              {t('Sample response excerpt')}
            </summary>
            <pre className='bg-muted mt-2 overflow-auto rounded-lg p-3'>
              {sample.response}
            </pre>
          </details>
          <details>
            <summary className='cursor-pointer'>
              {t('Troubleshoot a request')}
            </summary>
            <p className='text-muted-foreground mt-2 leading-relaxed'>
              {t(
                '401 · Check the key. 403 · Check model access. 404 · Verify the URL and model ID. 429 · Check limits and balance.'
              )}
            </p>
          </details>
        </>
      )}
      {extra.map((e) => (
        <div
          key={e.type + e.path}
          className='bg-muted flex items-center justify-between gap-2 rounded-lg px-3'
        >
          <code className='wrap-anywhere'>
            {e.method} {e.path || e.type}
          </code>
          {e.path && <CopyButton value={e.path} />}
        </div>
      ))}
    </div>
  )
}
