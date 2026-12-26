import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { AccessActions } from '../access-actions'
import { protocols, slugs, toolProtocols } from './connection'
import { Choices } from './samples'
import { Snippet } from './snippet'

const sources = [
  'https://learn.chatgpt.com/docs/config-file/config-reference',
  'https://code.claude.com/docs/en/llm-gateway-connect',
  'https://github.com/farion1231/cc-switch/blob/main/src-tauri/src/deeplink/provider.rs',
  'https://wb.tencentbuddy.com/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Model',
  'https://www.zcode.network/cn/docs/configuration/',
  'https://github.com/deepseek-ai/deepseek-harness/blob/master/docs/user/guide/providers.md',
  'https://docs.qoder.com/zh/qoder/custom-models',
  '',
]
export function ToolGuides({
  host,
  model,
  onProtocol,
  tool,
  setTool,
  protocol,
  returnTo,
  isAuthenticated,
}: {
  host: string
  model: string
  onProtocol: (n: number) => void
  tool: number
  setTool: (index: number) => void
  protocol: number
  returnTo: string
  isAuthenticated?: boolean
}) {
  const { t } = useTranslation()
  const tools = [
    'Codex CLI',
    'Claude Code',
    'CC Switch',
    'WorkBuddy',
    'ZCode',
    'DSH',
    'Qoder',
    t('Other AI tools'),
  ]
  const entries: [string, string[], ReactNode, string][] = [
    [
      t('Connect Codex CLI with Responses'),
      [
        t(
          'Confirm support for Responses, streaming and tool calls. Back up ~/.codex/config.toml on macOS or Linux, or %USERPROFILE%\\.codex\\config.toml on Windows.'
        ),
        t(
          'Merge the snippet below. Place model and model_provider before any [table] and update existing keys in place. Use lighting as the provider ID.'
        ),
        t(
          'Set LIGHTING_API_KEY in the shell that runs Codex using the setup command in Connection tests. Restart codex, check /status and ask for just OK.'
        ),
        t(
          'Check the time, model and status in usage logs. Test read-only file access if chat works but tools fail.'
        ),
      ],
      <Snippet
        key='config.toml · Merge example'
        title={t('config.toml · Merge example')}
        code={`model = "${
          model
        }"\nmodel_provider = "lighting"\n\n[model_providers.lighting]\nname = "Lighting"\nbase_url = "${
          host
        }/v1"\nenv_key = "LIGHTING_API_KEY"\nwire_api = "responses"`}
        filename='lighting-codex.example.toml'
      />,
      t(
        'Back up your CLI configuration first. If CC Switch manages it, edit the profile there to preserve changes when switching.'
      ),
    ],
    [
      t('Connect Claude Code with Messages'),
      [
        t(
          'Choose a Claude model with Messages access. Enter the gateway root URL. The client appends /v1/messages.'
        ),
        t(
          'Use the local key setup in Connection tests. Run these commands in that shell. Check /status if you have other sign-in methods.'
        ),
        t(
          'Ask for just OK in a new session. To persist settings, merge the non-sensitive fields into .claude/settings.json in your home directory. Supply the key locally.'
        ),
      ],
      [
        <Snippet
          key='macOS / Linux · Terminal'
          title={t('macOS / Linux · Terminal')}
          code={`export ANTHROPIC_BASE_URL="${
            host
          }"\nexport ANTHROPIC_AUTH_TOKEN="$LIGHTING_API_KEY"\nclaude --model "${
            model
          }"`}
        />,
        <Snippet
          key='Windows　·　PowerShell'
          title='Windows　·　PowerShell'
          code={`$env:ANTHROPIC_BASE_URL = "${
            host
          }"\n$env:ANTHROPIC_AUTH_TOKEN = $env:LIGHTING_API_KEY\nclaude --model "${
            model
          }"`}
        />,
        <Snippet
          key='settings.json · Non-sensitive fields only'
          title={t('settings.json · Non-sensitive fields only')}
          code={JSON.stringify(
            { env: { ANTHROPIC_BASE_URL: host, ANTHROPIC_MODEL: model } },
            null,
            2
          )}
          filename='lighting-claude.example.json'
        />,
      ],
      t(
        'This gateway has count_tokens disabled. Claude Code may estimate usage. Check permissions for auxiliary models if subtasks fail.'
      ),
    ],
    [
      t('Import into CC Switch from the console'),
      [
        t(
          'Install CC Switch and back up your profiles. In the console, open API Keys, find your key and select CC Switch in the row menu.'
        ),
        t(
          'Choose Claude, Codex or Gemini. Name the profile and select the primary model. Claude also supports separate Haiku, Sonnet and Opus choices.'
        ),
        t(
          'Select Open CC Switch. Confirm import and activation locally. Restart your client and send a request using the corresponding protocol.'
        ),
      ],
      <Snippet
        key='Manual checklist · No secrets'
        title={t('Manual checklist · No secrets')}
        code={`Claude    ${host}    Messages\nCodex     ${
          host
        }/v1    Responses\nGemini    ${host}    Gemini API\nModel ID   ${
          model
        }\nAPI Key    <LOCAL_ONLY>`}
        filename='lighting-cc-switch-checklist.txt'
      />,
      t(
        'Use this checklist for manual setup. It cannot be imported directly. Download Codex and Claude templates from their respective guides.'
      ),
    ],
    [
      t('Configure WorkBuddy with a custom API'),
      [
        t(
          'Open Settings → Models → Add custom model. Choose a custom API with OpenAI Chat compatibility.'
        ),
        t(
          'Use the Base URL when the client appends /chat/completions. Use the full endpoint only in full URL mode.'
        ),
        t(
          'Enter your API key and model ID and save. Switch models in chat. Try text first and then file access.'
        ),
      ],
      <Snippet
        key='Endpoint and model'
        title={t('Endpoint and model')}
        code={`Base URL    ${host}/v1\nEndpoint    ${
          host
        }/v1/chat/completions\nModel ID     ${model}`}
      />,
      t('Enable tools and images only when the model supports them.'),
    ],
    [
      t('Add a provider to ZCode'),
      [
        t(
          'Click the model name in chat. Open Manage models → Model settings, add a custom provider and name it Lighting.'
        ),
        t(
          'Choose OpenAI Chat or Anthropic compatibility and enter the corresponding URL and key. Add an authorized model ID.'
        ),
        t(
          'Select the model in a new session. Test a simple question and a read-only tool call.'
        ),
      ],
      <Snippet
        key='Choose one base URL'
        title={t('Choose one base URL')}
        code={`OpenAI Chat    ${host}/v1\nAnthropic      ${host}\nModel ID        ${
          model
        }`}
      />,
      t(
        'Check protocol and model support before enabling images or tool calls.'
      ),
    ],
    [
      t('Add a provider to DeepSeek Harness'),
      [
        t(
          'Open custom model APIs in model settings. Create a separate provider for each protocol.'
        ),
        t(
          'Select OpenAI Responses. Use a lowercase provider ID such as lighting-responses. Enter the base URL and your personal key.'
        ),
        t(
          'Fetch models or enter a model ID manually. Save and select the provider. Create separate profiles for Chat and Gemini.'
        ),
      ],
      <Snippet
        key='Custom model API'
        title={t('Custom model API')}
        code={`Provider ID    lighting-responses\nProtocol       openai-responses\nBase URL       ${
          host
        }/v1\nModel          ${model}`}
      />,
      t(
        'Sessions and credentials reference the provider ID. Choose it carefully. The Gemini API base URL uses /v1beta.'
      ),
    ],
    [
      t('Connect a custom model in Qoder'),
      [
        t(
          'Open Settings → Models → Add model. Under Provider, choose a custom OpenAI Compatible or Anthropic Compatible endpoint.'
        ),
        t(
          'For OpenAI, select Chat Completions or Responses and use the /v1 base URL. For Anthropic Messages use the gateway root. Enter your personal key and at least one authorized model ID.'
        ),
        t(
          'Match context length, vision and reasoning to the actual model. Validate and add, then switch to the model in chat. Check the protocol and URL if validation fails for all models, or permissions if only one fails.'
        ),
      ],
      <Snippet
        key='Qoder connection settings'
        title={t('Qoder connection settings')}
        code={`OpenAI Compatible     ${host}/v1\nAnthropic Compatible  ${
          host
        }\nModel ID              ${model}`}
      />,
      t(
        'In Qoder CLI use /model → Custom. Enterprise accounts need permission to add custom endpoints.'
      ),
    ],
    [
      t('Connect using the protocol supported by your tool'),
      [
        t(
          'Look for a custom provider, OpenAI Compatible, Base URL or custom API in settings.'
        ),
        t(
          'Check the request format first. Chat Completions and Responses usually require /v1. If a full endpoint is required, use the path for your selected protocol below.'
        ),
        t(
          'Enter your gateway key and model ID. Test chat, then streaming, images, tool calls or structured output as needed.'
        ),
      ],
      <Snippet
        key='Common base URLs'
        title={t('Common base URLs')}
        code={`OpenAI          ${host}/v1\nClaude Code     ${host}\nGemini REST     ${
          host
        }/v1beta`}
      />,
      t(
        'Some clients restrict providers or offer custom endpoints for specific features only. Check your version.'
      ),
    ],
  ]

  const [title, steps, block, note] = entries[tool]
  return (
    <section id='tools'>
      <div className='wrap tool-layout'>
        <div className='tool-heading'>
          <div className='k'>01　/　{t('Tool setup')}</div>
          <h2>{t('Choose your tool and follow the steps')}</h2>
          <p className='lead'>
            {t(
              'Sign in and create a key under API Keys. Check Models and pricing for the model ID and protocols available to your account. The public catalog may show fewer models.'
            )}
          </p>
        </div>
        <div className='tool-actions flex'>
          <AccessActions
            destination='/keys'
            returnTo={returnTo}
            isAuthenticated={isAuthenticated}
            showCatalog
          />
        </div>
        <div className='tools'>
          <Choices
            labels={tools}
            current={tool}
            onSelect={(i) => {
              setTool(i)
              if (i !== slugs.length - 1) onProtocol(toolProtocols[i])
            }}
          />
          <article id='guide' className='article'>
            <div className='row'>
              <h3>{title}</h3>
              {sources[tool] && (
                <a
                  className='small'
                  href={sources[tool]}
                  target='_blank'
                  rel='noreferrer'
                >
                  {t('Documentation')} ↗
                </a>
              )}
            </div>
            <ol>
              {steps.map((step) => (
                <li key={step}>{step}</li>
              ))}
            </ol>
            {block}
            <p className='note'>{note}</p>
            {tool !== slugs.length - 1 && protocol !== toolProtocols[tool] && (
              <p role='status'>
                {t(
                  'This guide uses {{protocol}}. Check the model before switching.',
                  { protocol: protocols[toolProtocols[tool]] }
                )}
              </p>
            )}
            <div className='row'>
              <a
                href='#test'
                onClick={() => {
                  if (tool !== slugs.length - 1) onProtocol(toolProtocols[tool])
                }}
              >
                {t('Set the URL and model, then copy the test code')} ↓
              </a>
              <a className='small' href={`/?tool=${slugs[tool]}#tools`}>
                {t('Link to this guide')} ↗
              </a>
            </div>
          </article>
        </div>
      </div>
    </section>
  )
}
