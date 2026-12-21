export const protocols = [
  'Chat Completions',
  'Responses',
  'Claude Messages',
  'Gemini',
]
export const paths = (model: string) => [
  '/v1/chat/completions',
  '/v1/responses',
  '/v1/messages',
  `/v1beta/models/${model}:generateContent`,
]

export const slugs = [
  'codex',
  'claude',
  'cc-switch',
  'workbuddy',
  'zcode',
  'dsh',
  'qoder',
  'other',
]
export const toolProtocols = [1, 2, 1, 0, 0, 1, 0, 0]
export function initialTool() {
  const slug = new URLSearchParams(window.location.search).get('tool')
  return Math.max(0, slugs.indexOf(slug || ''))
}
