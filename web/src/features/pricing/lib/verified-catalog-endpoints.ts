import { ENDPOINT_TYPES } from '../constants'
import type { CatalogEndpoint, PricingModel } from '../types'

// Exact model names with successful calls on the local gateway channels.
const responsesModels = new Set([
  'gpt-4.1',
  'gpt-5',
  'gpt-5-nano',
  'gpt-5.1',
  'gpt-5.5',
  'gpt-5.6-luna',
  'gpt-5.6-sol',
  'gpt-5.6-terra',
  'gpt-6-astra',
  'gpt-6-luna',
  'gpt-6-sol',
  'gpt-6.1-sol',
  'gpt-6.2-astra',
  'gpt-6.2-sol',
  'glm-5',
  'glm-5.3-flash',
  'kimi-k2.7-code',
  'qwen3.8-max',
])

const messagesModels = new Set([
  'gpt-5',
  'gpt-5-nano',
  'glm-5',
  'kimi-k2.6',
  'kimi-k2.7-code',
  'kimi-k2.7-code-highspeed',
  'kimi-k3',
  'MiniMax-M2.7',
  'MiniMax-M3',
  'gemini-3.7-flash',
])

export function withVerifiedCatalogEndpoints(
  model: PricingModel
): PricingModel {
  if (model.catalog_endpoint_display) return model

  const additional: CatalogEndpoint[] = []
  const modelName = model.model_name
  const types = model.supported_endpoint_types ?? []
  if (
    responsesModels.has(modelName) &&
    !types.includes(ENDPOINT_TYPES.OPENAI_RESPONSE)
  ) {
    additional.push({
      path: '/v1/responses',
      type: ENDPOINT_TYPES.OPENAI_RESPONSE,
    })
  }

  // Kimi K2.6 Messages was verified on channels in these groups. The API
  // already limits enable_groups to this viewer's catalog groups.
  const messagesInScope =
    modelName !== 'kimi-k2.6' ||
    model.enable_groups?.some(
      (group) => group === 'ElightCloud' || group === '内部组'
    )
  if (
    messagesInScope &&
    messagesModels.has(modelName) &&
    !types.includes(ENDPOINT_TYPES.ANTHROPIC)
  ) {
    additional.push({ path: '/v1/messages', type: ENDPOINT_TYPES.ANTHROPIC })
  }
  if (modelName === 'gpt-image-2') {
    additional.push({
      path: '/v1/images/edits',
      type: ENDPOINT_TYPES.IMAGE_GENERATION,
    })
  }
  if (additional.length === 0) return model

  return {
    ...model,
    catalog_endpoint_display: { additional_endpoints: additional },
  }
}
