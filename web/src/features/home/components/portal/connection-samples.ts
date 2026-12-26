import { protocols, slugs } from './connection'

type Probe = {
  host: string
  model: string
  protocol: number
  tool: number
  url: string
  body: string
  headers: Record<string, string>
}

export function connectionSamples(probe: Probe) {
  const { host, model, protocol, tool, url, body, headers } = probe
  const details = JSON.stringify({
    model,
    protocol: protocols[protocol],
    tool: slugs[tool],
  })
  const list = `${host}/v1/models`
  const requestId = 'X-Lighting-Request-Id'
  const authHeaders = JSON.stringify(headers)
    .replace('"$KEY"', 'key')
    .replace('"Bearer $KEY"', '"Bearer " + key')
  const python = `import json, os, sys, urllib.request, urllib.error
from datetime import datetime, timezone

key = os.environ["LIGHTING_API_KEY"]
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None

def check(stage, url, headers, body=None):
    info = dict(${details}, stage=stage, time=datetime.now(timezone.utc).isoformat())
    info.update(status="no_response", result="failed")
    try:
        request = urllib.request.Request(url, data=body, headers=headers)
        with urllib.request.build_opener(NoRedirect).open(request, timeout=60) as response:
            info.update(status=response.status, request_id=response.headers.get("${requestId}"))
            data = json.load(response)
        if data.get("error"):
            info["result"] = "business_error"
        elif stage == "models":
            if any(item["id"] == info["model"] for item in data["data"]):
                info["result"] = "visible"
            else:
                info["result"] = "model_missing"
        elif ${
          [
            'data["choices"][0]["finish_reason"] == "stop" and data["choices"][0]["message"]["content"].strip() == "OK"',
            'data["status"] == "completed" and any(part.get("text", "").strip() == "OK" for item in data["output"] if item["type"] == "message" for part in item["content"] if part["type"] == "output_text")',
            'data["stop_reason"] == "end_turn" and any(part.get("text", "").strip() == "OK" for part in data["content"] if part["type"] == "text")',
            'data["candidates"][0]["finishReason"] == "STOP" and any(part.get("text", "").strip() == "OK" for part in data["candidates"][0]["content"]["parts"])',
          ][protocol]
        }:
            info["result"] = "completed"
        else:
            info["result"] = "unconfirmed"
    except urllib.error.HTTPError as error:
        info.update(status=error.code, request_id=error.headers.get("${requestId}"), result="http_error")
    except (OSError, ValueError, KeyError, TypeError, IndexError, AttributeError):
        info["result"] = "unconfirmed"
    print(json.dumps(info))
    if info["result"] not in ("visible", "completed"):
        sys.exit(1)

check("models", "${list}", {"Authorization": "Bearer " + key})
if "--generate" in sys.argv:
    body = ${body}
    check("generate", "${url}", ${authHeaders}, json.dumps(body).encode())`
  const node = `const key = process.env.LIGHTING_API_KEY
if (!key) throw new Error("Missing LIGHTING_API_KEY")
async function check(stage, url, options) {
  const info = { ...${details}, stage, time: new Date().toISOString(), status: "no_response" }
  try {
    const response = await fetch(url, { ...options, redirect: "error", signal: AbortSignal.timeout(60000) })
    info.status = response.status
    info.request_id = response.headers.get("${requestId}")
    if (!response.ok) {
      info.result = "http_error"
    } else {
      const data = await response.json()
      if (data.error) info.result = "business_error"
      else if (stage === "models") {
        info.result = data.data.some(item => item.id === info.model) ? "visible" : "model_missing"
      } else {
        const complete = ${
          [
            'data.choices[0].finish_reason === "stop" && data.choices[0].message.content.trim() === "OK"',
            'data.status === "completed" && data.output.some(item => item.type === "message" && item.content.some(p => p.type === "output_text" && p.text.trim() === "OK"))',
            'data.stop_reason === "end_turn" && data.content.some(p => p.type === "text" && p.text.trim() === "OK")',
            'data.candidates[0].finishReason === "STOP" && data.candidates[0].content.parts.some(p => p.text?.trim() === "OK")',
          ][protocol]
        }
        info.result = complete ? "completed" : "unconfirmed"
      }
    }
  } catch {
    info.result = "unconfirmed"
  }
  console.log(JSON.stringify(info))
  if (!["visible", "completed"].includes(info.result)) process.exitCode = 1
}
await check("models", "${list}", { headers: { Authorization: "Bearer " + key } })
if (!process.exitCode && process.argv.includes("--generate")) {
  await check("generate", "${url}", {
    method: "POST", headers: ${authHeaders},
    body: ${JSON.stringify(body)}
  })
}`
  const diagnostic = (stage: string) =>
    `time=$(date -u +%FT%TZ) stage=${stage} model=${model} protocol=${protocols[protocol]} tool=${slugs[tool]} status=%{http_code} request_id=%header{${requestId}}`
  const shell = (
    stage: string,
    endpoint: string,
    auth: string,
    options: string
  ) =>
    `printf '%s\\n' ${auth} | curl -sS --max-time 60 "${endpoint}" \\\n  ${options} \\\n  -w "\\n${diagnostic(stage)}\\n"`
  const powershell = (
    stage: string,
    endpoint: string,
    options: string
  ) => `$result = [ordered]@{ time=(Get-Date).ToUniversalTime().ToString("o"); stage="${stage}"; model="${model}"; protocol="${protocols[protocol]}"; tool="${slugs[tool]}"; status="no_response" }
try {
  $response = Invoke-WebRequest -UseBasicParsing -MaximumRedirection 0 -TimeoutSec 60 -Uri '${endpoint}' ${options}
  $result.status = [int]$response.StatusCode
  $result.request_id = $response.Headers['${requestId}'] -join ','
  $content = $response.Content
  if ($content -is [byte[]]) { $content = [Text.Encoding]::UTF8.GetString($content) }
  $content | ConvertFrom-Json -ErrorAction Stop | ConvertTo-Json -Depth 20
} catch {
  if ($_.Exception.Response) {
    $result.status = [int]$_.Exception.Response.StatusCode
    $headers = $_.Exception.Response.Headers
    if ($headers -is [System.Net.WebHeaderCollection]) {
      $result.request_id = $headers['${requestId}']
    } elseif ($headers.Contains('${requestId}')) {
      $result.request_id = $headers.GetValues('${requestId}') -join ','
    }
  }
  $result.result = 'unconfirmed'
}
$result | ConvertTo-Json -Compress`
  const shellHeaders = Object.entries(headers)
    .map(
      ([key, value]) =>
        `"${key}: ${value.replace('$KEY', '$LIGHTING_API_KEY')}"`
    )
    .join(' ')
  const psHeaders = Object.entries(headers)
    .map(
      ([key, value]) =>
        `'${key}' = "${value.replace('$KEY', '$env:LIGHTING_API_KEY')}"`
    )
    .join('; ')
  return {
    python,
    node,
    listShell: shell(
      'models',
      list,
      '"Authorization: Bearer $LIGHTING_API_KEY"',
      '-H @-'
    ),
    generateShell: shell(
      'generate',
      url,
      shellHeaders,
      `-H @- --data '${body}'`
    ),
    listPS: powershell(
      'models',
      list,
      '-Headers @{ Authorization = "Bearer $env:LIGHTING_API_KEY" }'
    ),
    generatePS: powershell(
      'generate',
      url,
      `-Method Post -Headers @{ ${psHeaders} } -Body '${body}'`
    ),
  }
}
