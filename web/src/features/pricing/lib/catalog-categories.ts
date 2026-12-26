import type { TFunction } from 'i18next'

import { ENDPOINT_TYPES } from '../constants'
import type { PricingModel } from '../types'
import { getCatalogEndpointTypes } from './catalog-endpoints'

// The performance summary endpoint accepts at most 50 recent models.
export const catalogPageSizes = [10, 20, 50] as const

export const catalogCategories = [
  'text',
  'multimodal',
  'image',
  'video',
  'embeddings',
  'audio',
  'other',
] as const
export type CatalogCategory = (typeof catalogCategories)[number]

export function categoryNames(t: TFunction) {
  return {
    all: t('All Models'),
    text: t('Text'),
    multimodal: t('Multimodal'),
    image: t('Image'),
    video: t('Video'),
    embeddings: t('Vector'),
    audio: t('Audio'),
    other: t('Other'),
  }
}

const chatEndpoints = new Set<string>([
  ENDPOINT_TYPES.OPENAI,
  ENDPOINT_TYPES.OPENAI_RESPONSE,
  ENDPOINT_TYPES.ANTHROPIC,
  ENDPOINT_TYPES.GEMINI,
])

export function catalogCategory(model: PricingModel): CatalogCategory {
  const types = getCatalogEndpointTypes(model)
  const output = model.output_modalities ?? []
  const capabilities = model.capabilities ?? []
  if (
    types.includes(ENDPOINT_TYPES.EMBEDDINGS) ||
    capabilities.includes('embeddings')
  ) {
    return 'embeddings'
  }
  if (types.includes(ENDPOINT_TYPES.OPENAI_VIDEO) || output.includes('video')) {
    return 'video'
  }
  if (
    types.includes(ENDPOINT_TYPES.IMAGE_GENERATION) ||
    output.includes('image')
  ) {
    return 'image'
  }
  if (output.includes('audio')) return 'audio'
  if (
    capabilities.includes('vision') ||
    model.input_modalities?.some((input) => input !== 'text')
  ) {
    return 'multimodal'
  }
  if (
    output.includes('text') ||
    types.some((type) => chatEndpoints.has(type))
  ) {
    return 'text'
  }
  return 'other'
}
