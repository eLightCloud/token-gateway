import { useTranslation } from 'react-i18next'

import { HomeLink } from '../home-link'
import { Snippet } from './snippet'

function queryCommand(url: string, credential: string) {
  return `printf 'Authorization: Bearer %s\\n' "$${credential}" | curl --fail-with-body --silent --show-error --max-time 30 -H @- "${url}"`
}

export function AfterCall({
  host,
  returnTo,
}: {
  host?: string
  returnTo: string
}) {
  const { t } = useTranslation()
  return (
    <section className='panel'>
      <h3>{t('After your first call')}</h3>
      <div className='flex flex-wrap gap-3'>
        <HomeLink className='btn' href='/usage-logs'>
          {t('Usage Logs')}
        </HomeLink>
        <HomeLink className='btn' href='/wallet'>
          {t('Personal wallet')}
        </HomeLink>
        <HomeLink
          className='btn'
          href={`/keys?connection=${encodeURIComponent(returnTo)}`}
        >
          {t('API Keys')}
        </HomeLink>
      </div>
      <p>
        {t(
          'Check the time and model in Usage Logs. If the record is delayed, keep the request ID and wait before retrying.'
        )}
      </p>
      {host && (
        <Snippet
          title={t('Check API key usage in USD')}
          code={queryCommand(`${host}/api/usage/cost/`, 'LIGHTING_API_KEY')}
        />
      )}
      <p>
        {t(
          'The key shows its own limit and usage. Account totals appear only when the key can query user quota. Check your subscription separately.'
        )}
      </p>
      <p>
        {t(
          'For balance monitoring, create a personal access token with balance:read under Security & Access.'
        )}
      </p>
      {host && (
        <>
          <Snippet
            title={t('Check wallet balance in USD')}
            code={`printf "PAT: " >&2
IFS= read -rs LIGHTING_BALANCE_PAT </dev/tty && ${queryCommand(`${host}/api/billing/self/balance`, 'LIGHTING_BALANCE_PAT')}
unset LIGHTING_BALANCE_PAT`}
          />
          <details>
            <summary className='cursor-pointer'>
              {t('Windows PowerShell')}
            </summary>
            <Snippet
              title={t('Check API key usage in USD')}
              code={`Invoke-RestMethod -Uri '${host}/api/usage/cost/' -MaximumRedirection 0 -TimeoutSec 30 -Headers @{Authorization = "Bearer $env:LIGHTING_API_KEY"} | ConvertTo-Json -Depth 5`}
            />
            <Snippet
              title={t('Check wallet balance in USD')}
              code={`$pat = Read-Host "PAT" -AsSecureString
try {
  $credential = [System.Net.NetworkCredential]::new("", $pat)
  Invoke-RestMethod -Uri '${host}/api/billing/self/balance' -MaximumRedirection 0 -TimeoutSec 30 -Headers @{Authorization = "Bearer $($credential.Password)"} | ConvertTo-Json -Depth 5
} finally {
  Remove-Variable pat, credential -ErrorAction SilentlyContinue
}`}
            />
          </details>
        </>
      )}
      <p>
        {t(
          'Use the request time, model, protocol, status and request ID for support. Keep keys, prompts and response bodies private.'
        )}
      </p>
    </section>
  )
}
