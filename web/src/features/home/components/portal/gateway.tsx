import { useQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Input } from '@/components/ui/input'
import { activePublications, homeContact } from '@/lib/publications'
import { statusQueryOptions } from '@/lib/status-query'

import { HomeSections } from '../home-navigation'
import { initialTool, toolProtocols, paths, protocols } from './connection'
import { Governance, Monitoring } from './operations'
import { Choices, Samples } from './samples'
import { ToolGuides } from './tool-guides'
import { Banner, Contacts, Reminder, Updates } from './updates'

export function Gateway({ isAuthenticated }: { isAuthenticated?: boolean }) {
  const { t } = useTranslation()
  const { data } = useQuery({
    ...statusQueryOptions,
    notifyOnChangeProps: ['data', 'dataUpdatedAt'],
  })
  const items = activePublications(data)
  const [protocol, setProtocol] = useState(() => toolProtocols[initialTool()])
  const [address, setAddress] = useState<string>()
  const [modelId, setModelId] = useState('YOUR_MODEL_ID')
  const configured =
    typeof data?.server_address === 'string' ? data.server_address : ''
  const base =
    address ?? (configured || window.location.origin).replace(/\/+$/, '')
  const root = base.trim().replace(/\/+$/, '')
  const id = modelId.trim()
  const valid =
    /^(?:https:\/\/[a-z0-9.-]+|http:\/\/(?:localhost|127\.0\.0\.1))(:\d{1,5})?(\/[a-z0-9._~-]+)*$/i.test(
      root
    ) &&
    !/(\/v1|\/v1beta)$/i.test(root) &&
    !root.includes('..') &&
    /^[a-z0-9][a-z0-9._:/-]*$/i.test(id) &&
    !id.includes('..') &&
    !/^sk-/i.test(id)
  const host = valid ? root : 'https://gateway.example.com'
  const model = valid ? id : 'YOUR_MODEL_ID'
  const protocolDescriptions = [
    t('Unified API · OpenAI Chat compatible apps'),
    t('OpenAI format · Codex CLI and coding tools'),
    t('Anthropic format · Claude Code'),
    t('Google format · Gemini generation'),
  ]
  const auth = [
    'Bearer Key',
    'Bearer Key',
    'x-api-key + anthropic-version',
    'x-goog-api-key',
  ]
  useEffect(() => {
    const hash = window.location.hash.slice(1)
    const legacy: Record<string, string> = {
      scenarios: 'tools',
      quickstart: 'test',
      governance: 'govern',
      monitoring: 'monitor',
    }
    const section = legacy[hash] ?? hash
    if (/^(tools|test|govern|monitor|news|contact)$/.test(section)) {
      document.querySelector(`#${section}`)?.scrollIntoView?.()
    }
  }, [])
  return (
    <div className='lighting-portal'>
      <nav className='mobile-sections'>
        <HomeSections />
      </nav>
      <Banner
        item={
          items.find((item) => item.featured) ??
          items.find((item) => item.pinned) ??
          items[0]
        }
      />
      <div className='wrap hero'>
        <div>
          <div className='k'>{t('Enterprise AI gateway')}　/　LIGHTING</div>
          <h1>
            {t('One gateway,')}
            <br />
            <span>{t('your AI tools.')}</span>
          </h1>
          <p className='lead'>
            {t(
              'Keep using your AI assistants, IDEs and coding agents. Call multiple models through one API or use native provider protocols. Allocate credit, manage permissions and track cost by member and model.'
            )}
          </p>
          <div className='flex'>
            <a className='btn primary' href='#tools'>
              {t('Set up my tool')}　→
            </a>
            <a className='btn' href='#test'>
              {t('Test API connectivity')}
            </a>
          </div>
          <a href='#govern'>{t('For admins · Allocate a budget')} ↘</a>
        </div>
        <div className='preview'>
          <div className='row'>
            <div className='k'>{t('Connection preview')}</div>
            <small>{t('Select a protocol to see its path')}</small>
          </div>
          <hr />
          <div className='path'>
            <img src='/lighting-mark.svg' alt='' />
            <div>
              <b>Lighting Gateway</b>
              <small>{t('Personal key · Model access · Usage metering')}</small>
            </div>
          </div>
          <Choices
            labels={protocols}
            current={protocol}
            onSelect={setProtocol}
          />
          <small>{protocolDescriptions[protocol]}</small>
          <pre>POST {paths(model)[protocol]}</pre>
          <hr />
          <div className='row'>
            <small>{auth[protocol]}</small>
            <a className='btn' href='#test'>
              {t('View request example')} →
            </a>
          </div>
        </div>
      </div>
      <ToolGuides
        host={host}
        model={model}
        isAuthenticated={isAuthenticated}
        onProtocol={setProtocol}
      />
      <section id='test'>
        <div className='wrap'>
          <div className='k'>
            02　/　{t('Connection tests and code samples')}
          </div>
          <h2>{t('From the model list to your first reply')}</h2>
          <p className='lead'>
            {t(
              'Run examples in your terminal or on your server. This page generates code locally without collecting keys or sending model requests. Generated replies may incur charges.'
            )}
          </p>
          <div className='inputs'>
            <label>
              {t('Gateway root URL without /v1')}
              <Input
                autoComplete='off'
                spellCheck={false}
                value={base}
                onChange={(e) => setAddress(e.target.value)}
              />
            </label>
            <label>
              {t('Model ID for this protocol')}
              <Input
                autoComplete='off'
                spellCheck={false}
                value={modelId}
                maxLength={256}
                onChange={(e) => setModelId(e.target.value)}
              />
            </label>
          </div>
          <p id='valid' className='small' aria-live='polite'>
            {valid
              ? t(
                  'Templates update with these values. Replace placeholders and verify the gateway domain before running any command.'
                )
              : t(
                  'Use an HTTPS root URL and a valid model ID. Showing placeholders until corrected.'
                )}
          </p>
          <div className='base-url'>
            <b>OpenAI Base URL</b>
            <code>{host}/v1</code>
            <CopyButton
              aria-label={t('Copy OpenAI Base URL')}
              value={`${host}/v1`}
            />
          </div>
          <Choices
            labels={protocols}
            current={protocol}
            onSelect={setProtocol}
          />
          <Samples protocol={protocol} host={host} model={model} />
          <details>
            <summary>{t('401, 403 or model unavailable')}</summary>
            <p>
              {t(
                'For 401 check the gateway key, spaces, expiry and headers. For 403 check allowed models and source IP. For model_not_found check the model ID, group and protocol. Listing models only confirms catalog access.'
              )}
            </p>
          </details>
          <details>
            <summary>
              {t('404, 429 or a tool fails after a successful test')}
            </summary>
            <p>
              {t(
                'Check for duplicate paths such as /v1/v1. For 429 pause retries and check rate and concurrency limits. Retest with the actual protocol, streaming, tools and auxiliary models. For 5xx retain the request ID, time and error code.'
              )}
            </p>
          </details>
        </div>
      </section>
      <Governance />
      <Monitoring onProtocol={setProtocol} />
      <Updates items={items} />
      <Contacts
        hasUpdates={items.length > 0}
        contact={homeContact(data?.home_contact)}
      />
      <Reminder items={items} />
    </div>
  )
}
