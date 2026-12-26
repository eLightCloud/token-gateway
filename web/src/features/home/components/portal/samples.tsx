import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

import { paths, protocols } from './connection'
import { connectionSamples } from './connection-samples'
import { Snippet } from './snippet'

export function Choices({
  labels,
  current,
  onSelect,
}: {
  labels: string[]
  current: number
  onSelect: (index: number) => void
}) {
  return (
    <div className='tabs'>
      {labels.map((label, index) => (
        <Button
          key={label}
          variant='outline'
          aria-pressed={current === index}
          onClick={() => onSelect(index)}
        >
          {label}
        </Button>
      ))}
    </div>
  )
}
export function Samples({
  host,
  model,
  protocol,
  tool,
}: {
  host: string
  model: string
  protocol: number
  tool: number
}) {
  const { t } = useTranslation()
  const [lang, setLang] = useState(0)
  const i = protocol,
    url = host + paths(model)[i],
    text = 'Reply with OK only.',
    messages = [{ role: 'user', content: text }]
  const body = [
    { model, messages },
    { model, input: text },
    { model, max_tokens: 64, messages },
    { contents: [{ parts: [{ text }] }] },
  ][i]
  const json = JSON.stringify(body)
  const headers = [
    ['Authorization', 'Bearer '],
    ['Authorization', 'Bearer '],
    ['x-api-key', ''],
    ['x-goog-api-key', ''],
  ][i]
  const [h, pre] = headers,
    ver = i === 2
  const out = [
    'choices[0].message.content',
    'output[] (type=message) → content[] (type=output_text) → .text',
    'content[] (type=text) → .text',
    'candidates[0].content.parts[].text',
  ][i]
  const sample = connectionSamples({
    host,
    model,
    protocol,
    tool,
    url,
    body: json,
    headers: {
      [h]: `${pre}$KEY`,
      ...(ver ? { 'anthropic-version': '2023-06-01' } : {}),
      'Content-Type': 'application/json',
    },
  })
  const sh =
    'printf "Gateway Key: " >&2\nIFS= read -rs LIGHTING_API_KEY </dev/tty\nprintf "\\n"\nexport LIGHTING_API_KEY'
  const ps =
    '$secret = Read-Host "Gateway Key" -AsSecureString\n$env:LIGHTING_API_KEY = [System.Net.NetworkCredential]::new("", $secret).Password'
  const setup = lang === 0 ? sh : ps
  const file = lang === 2 ? 'lighting-test.py' : 'lighting-test.mjs'
  const run = lang === 2 ? 'python3' : 'node'
  const listTitle = t('01 · List models without generating content')
  const generateTitle = t('02 · Generate a reply, charges may apply')
  const examples =
    lang < 2 ? (
      <>
        <Snippet
          title={
            lang === 0 ? t('Setup · Bash or Zsh') : t('Setup · PowerShell')
          }
          code={setup}
        />
        <Snippet
          title={listTitle}
          code={lang === 0 ? sample.listShell : sample.listPS}
        />
        <Snippet
          title={generateTitle}
          code={lang === 0 ? sample.generateShell : sample.generatePS}
        />
      </>
    ) : (
      <>
        <Snippet
          title={
            lang === 2
              ? t('Python 3 · Standard library only')
              : t('Node.js · Save as .mjs and run')
          }
          code={lang === 2 ? sample.python : sample.node}
          filename={file}
        />
        <Snippet title={t('Setup · Bash or Zsh')} code={sh} />
        <Snippet title={t('Setup · PowerShell')} code={ps} />
        <Snippet title={listTitle} code={`${run} ${file}`} />
        <Snippet title={generateTitle} code={`${run} ${file} --generate`} />
      </>
    )

  return (
    <div className='panel'>
      <div className='row'>
        <h3>{protocols[i]}</h3>
        <small>{t('Set the key locally')}</small>
      </div>
      <Choices
        labels={[
          'macOS / Linux',
          'Windows PowerShell',
          'Python 3',
          'Node.js 18+',
        ]}
        current={lang}
        onSelect={setLang}
      />
      <p className='small'>
        {lang < 2
          ? t(
              'Enter your key at the hidden prompt. Close the shell when finished.'
            )
          : t(
              'Follow the terminal setup for your OS to set LIGHTING_API_KEY first. Run the program on the server.'
            )}
      </p>
      {examples}
      <p className='note'>
        {t(
          'Check the model ID in the list before generating. A completed reply must include OK and the protocol’s completion signal.'
        )}
      </p>
      {lang >= 2 && (
        <p className='note'>
          {t(
            'Save the script first. Run it without arguments to list models. Use --generate only when you are ready to send a paid request.'
          )}
        </p>
      )}
      <p className='note'>
        {t(
          'Look for OK in {{field}}. Check the request status, time and model in Usage Logs. If only listing models works, check the protocol and key permissions.',
          { field: out }
        )}
      </p>
    </div>
  )
}
