import type { PricingData, PricingModel } from '../types'

const protocols: Record<string, string> = {
  '/v1/chat/completions': 'Chat Completions',
  '/v1/responses': 'Responses',
  '/v1/messages': 'Messages',
  '/v1beta/models/{model}:generateContent': 'Gemini',
  '/v1/embeddings': 'Embeddings',
  '/v1/images/generations': 'Images',
  '/v1/videos': 'Videos',
}

export function catalogEndpoints(
  model: PricingModel,
  map: PricingData['supported_endpoint']
) {
  const display = model.catalog_endpoint_display
  if (display?.status) return []
  const paths = display?.endpoints ?? [
    ...(model.supported_endpoint_types ?? []).map((type) => ({
      type,
      path: map[type]?.path ?? '',
    })),
    ...(display?.additional_endpoints ?? []),
  ]
  return paths.map(({ type, path }) => {
    const method = (map[type]?.method ?? 'POST').toUpperCase()
    return {
      type,
      path,
      method,
      label: Object.hasOwn(protocols, path) ? protocols[path] : path || type,
    }
  })
}

export function catalogSample(
  host: string,
  model: string,
  endpoint: ReturnType<typeof catalogEndpoints>[number]
) {
  const base = host
    .trim()
    .replace(/\/+$/, '')
    .replace(/\/v1(beta)?$/i, '')
  if (
    !/^https:\/\/[a-z0-9.-]+(:\d{1,5})?(\/[a-z0-9._~-]+)*$/i.test(base) &&
    !/^http:\/\/(localhost|127\.0\.0\.1)(:\d{1,5})?(\/[a-z0-9._~-]+)*$/i.test(
      base
    )
  ) {
    return
  }
  if (
    base.includes('..') ||
    !URL.canParse(base) ||
    !/^[a-z0-9][a-z0-9._:/-]*$/i.test(model) ||
    model.includes('..') ||
    /^sk-/i.test(model)
  ) {
    return
  }
  if (!Object.hasOwn(protocols, endpoint.path)) return
  const protocol = protocols[endpoint.path]
  if (endpoint.method !== 'POST' || !protocol) return
  const url = base + endpoint.path.replace('{model}', model)
  const text = 'Reply with OK only.'
  const messages = [{ role: 'user', content: text }]
  const prompt = 'A lighthouse above the sea at sunrise'
  const examples: Record<string, [object, string, object]> = {
    'Chat Completions': [
      { model, messages },
      'choices[0].message.content',
      { choices: [{ message: { content: 'OK' } }] },
    ],
    Responses: [
      { model, input: text },
      'output → message → content → output_text → text',
      {
        output: [
          { type: 'message', content: [{ type: 'output_text', text: 'OK' }] },
        ],
      },
    ],
    Messages: [
      { model, max_tokens: 64, messages },
      'content → text',
      { content: [{ type: 'text', text: 'OK' }] },
    ],
    Gemini: [
      { contents: [{ parts: [{ text }] }] },
      'candidates[0].content.parts[0].text',
      { candidates: [{ content: { parts: [{ text: 'OK' }] } }] },
    ],
    Embeddings: [
      { model, input: 'Lighting' },
      'data[0].embedding',
      { data: [{ embedding: [0.015, -0.028, 0.031] }] },
    ],
    Images: [{ model, prompt }, 'data[0]', { data: [{ b64_json: '…' }] }],
    Videos: [{ model, prompt }, 'id', { id: '…', status: 'queued' }],
  }
  const [body, field, response] = examples[protocol]
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  let key = 'Authorization'
  if (protocol === 'Messages') {
    key = 'x-api-key'
    headers['anthropic-version'] = '2023-06-01'
  }
  if (protocol === 'Gemini') key = 'x-goog-api-key'
  const samples = buildSamples(
    url,
    body,
    headers,
    key,
    key === 'Authorization' ? 'Bearer ' : ''
  )
  return { url, field, response: JSON.stringify(response, null, 2), samples }
}
function buildSamples(
  url: string,
  body: object,
  headers: Record<string, string>,
  key: string,
  prefix: string
) {
  const json = JSON.stringify(body, null, 2)
  const lines = Object.entries(headers).map(([k, v]) => `-H "${k}: ${v}"`)
  const auth = '${LIGHTING_API_KEY:?Missing LIGHTING_API_KEY}'
  const curl = [
    `curl -sS "${url}"`,
    ...lines,
    `-H "${key}: ${prefix}${auth}"`,
    `-d '${json}'`,
  ].join(' \\\n  ')
  const python = `import getpass, http.client, json

key = getpass.getpass("Lighting API Key: ").strip()
if not key:
    raise SystemExit("Missing API key")
headers = ${JSON.stringify(headers)}
headers["${key}"] = "${prefix}" + key
body = ${json}
conn = http.client.${url.startsWith('https:') ? 'HTTPS' : 'HTTP'}Connection("${new URL(url).host}", timeout=90)
conn.request("POST", "${new URL(url).pathname}", json.dumps(body), headers)
print(conn.getresponse().read().decode())`
  const node = `const key = process.env.LIGHTING_API_KEY
if (!key) throw Error("Missing LIGHTING_API_KEY")
const headers = ${JSON.stringify(headers)}
headers["${key}"] = "${prefix}" + key
const body = ${json}
const response = await fetch("${url}", {
  method: "POST", headers, redirect: "error",
  body: JSON.stringify(body)
})
console.log(await response.json())`
  const extra = headers['anthropic-version']
    ? '\n  "anthropic-version" = "2023-06-01"'
    : ''
  const powershell = `$secret = Read-Host "Lighting API Key" -AsSecureString
$key = [System.Net.NetworkCredential]::new("", $secret).Password
try {
  if (!$key) { throw "Missing API key" }
  $headers = @{
    "${key}" = "${prefix}$key"${extra}
  }
  $body = '${json}'
  $url = "${url}"
  Invoke-RestMethod -Method Post -Uri $url -Headers $headers -ContentType "application/json" -Body $body -MaximumRedirection 0 | ConvertTo-Json -Depth 20
} finally {
  Remove-Variable key, secret, headers -ErrorAction SilentlyContinue
}`
  return {
    cURL: curl,
    'Python 3': python,
    'Node.js': node,
    PowerShell: powershell,
  }
}
