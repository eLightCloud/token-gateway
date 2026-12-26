import type { TFunction } from 'i18next'

import type { PricingData, PricingModel } from '../types'

export function getCatalogEndpointLabels(model: PricingModel, t: TFunction) {
  const display = model.catalog_endpoint_display
  if (!display) return model.supported_endpoint_types ?? []
  if (display.status === 'disabled') return [t('Disabled globally')]
  if (display.status === 'unavailable') return [t('Not available')]
  if (display.endpoints) {
    return display.endpoints.map((endpoint) => endpoint.path)
  }
  return [
    ...(model.supported_endpoint_types ?? []),
    ...(display.additional_endpoints ?? []).map((endpoint) => endpoint.path),
  ]
}

export function getCatalogEndpointTypes(model: PricingModel) {
  const display = model.catalog_endpoint_display
  if (!display) return model.supported_endpoint_types ?? []
  if (display.status) return []
  if (display.endpoints) {
    return display.endpoints.map((endpoint) => endpoint.type)
  }
  return [
    ...(model.supported_endpoint_types ?? []),
    ...(display.additional_endpoints ?? []).map((endpoint) => endpoint.type),
  ]
}

export function matchesEndpoint(
  model: PricingModel,
  query: string,
  endpointMap?: PricingData['supported_endpoint']
) {
  const display = model.catalog_endpoint_display
  if (display?.status) return false
  const paths = display?.endpoints ?? display?.additional_endpoints ?? []
  if (paths.some((endpoint) => endpoint.path.toLowerCase().includes(query))) {
    return true
  }
  return getCatalogEndpointTypes(model).some((type) => {
    if (type.toLowerCase().includes(query)) return true
    if (display?.endpoints) return false
    return endpointMap?.[type]?.path?.toLowerCase().includes(query)
  })
}
