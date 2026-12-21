import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

import { paths, protocols } from './connection'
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
}: {
  host: string
  model: string
  protocol: number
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
    'output → message → content → output_text',
    'content[0].text',
    'candidates[0].content.parts[0].text',
  ][i]
  const get = `${host}/v1/models`

  const sh =
    'printf "Gateway Key: " >&2\nIFS= read -rs LIGHTING_API_KEY </dev/tty\nprintf "\\n"\nexport LIGHTING_API_KEY'
  const ps =
    '$secret = Read-Host "Gateway Key" -AsSecureString\n$env:LIGHTING_API_KEY = [System.Net.NetworkCredential]::new("", $secret).Password'
  const s1 = [
    <Snippet
      key='Setup · Bash or Zsh'
      title={t('Setup · Bash or Zsh')}
      code={sh}
    />,
    <Snippet
      key='01 · List models without generating content'
      title={t('01 · List models without generating content')}
      code={`curl -sS -i --max-time 30 "${
        get
      }" \\\n  -H "Authorization: Bearer $LIGHTING_API_KEY"`}
    />,
    <Snippet
      key='02 · Generate a reply, charges may apply'
      title={t('02 · Generate a reply, charges may apply')}
      code={`curl -sS -i --max-time 60 "${url}" \\\n  -H "${h}: ${
        pre
      }$LIGHTING_API_KEY" \\\n${
        ver ? '  -H "anthropic-version: 2023-06-01" \\\n' : ''
      }  -H "Content-Type: application/json" \\\n  --data '${json}'`}
    />,
  ]
  const s2 = [
    <Snippet
      key='Setup · PowerShell'
      title={t('Setup · PowerShell')}
      code={ps}
    />,
    <Snippet
      key='01 · List models without generating content'
      title={t('01 · List models without generating content')}
      code={`$auth = @{ Authorization = "Bearer $env:LIGHTING_API_KEY" }\n(Invoke-RestMethod -Uri '${
        get
      }' -Headers $auth -TimeoutSec 30).data | Select-Object id`}
    />,
    <Snippet
      key='02 · Generate a reply, charges may apply'
      title={t('02 · Generate a reply, charges may apply')}
      code={`$headers = @{ '${h}' = "${pre}$env:LIGHTING_API_KEY"${
        ver ? "; 'anthropic-version' = '2023-06-01'" : ''
      } }\n$body = '${json}'\nInvoke-RestMethod -Uri '${
        url
      }' -Method Post -Headers $headers -ContentType 'application/json' -Body $body -TimeoutSec 60 | ConvertTo-Json -Depth 20`}
    />,
  ]
  const py = (
    <Snippet
      title={t('Python 3 · Standard library only')}
      code={`import json, os, urllib.request\n\nkey = os.environ["LIGHTING_API_KEY"]\nheaders = {\n    "${
        h
      }": "${pre}" + key,\n${
        ver ? '    "anthropic-version": "2023-06-01",\n' : ''
      }    "Content-Type": "application/json",\n}\nbody = ${JSON.stringify(
        body,
        null,
        4
      )}\nreq = urllib.request.Request(\n    "${
        url
      }", data=json.dumps(body).encode(), headers=headers\n)\nwith urllib.request.urlopen(req, timeout=60) as response:\n    print(json.load(response))`}
      filename='lighting-test.py'
    />
  )
  const js = (
    <Snippet
      title={t('Node.js · Save as .mjs and run')}
      code={`const key = process.env.LIGHTING_API_KEY\nif (!key) throw new Error("Missing LIGHTING_API_KEY")\nconst res = await fetch("${
        url
      }", {\n  method: "POST",\n  redirect: "error",\n  signal: AbortSignal.timeout(60000),\n  headers: {\n    "${
        h
      }": "${pre}" + key,\n${
        ver ? '    "anthropic-version": "2023-06-01",\n' : ''
      }    "Content-Type": "application/json"\n  },\n  body: JSON.stringify(${
        json
      })\n})\nif (!res.ok) throw new Error("HTTP " + res.status)\nconsole.log(await res.json())`}
      filename='lighting-test.mjs'
    />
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
      {[s1, s2, py, js][lang]}
      <p className='note'>
        {t(
          'Look for HTTP 200 and OK in {{field}}. Verify the time and model in usage logs. If only listing models works, check protocol and key permissions.',
          { field: out }
        )}
      </p>
    </div>
  )
}
