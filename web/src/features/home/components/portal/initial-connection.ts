import { initialTool, protocols, slugs, toolProtocols } from './connection'

export function validModelId(model: string) {
  return (
    /^[a-z0-9][a-z0-9._:/-]{0,255}$/i.test(model) &&
    !model.includes('..') &&
    !/^sk-/i.test(model)
  )
}

export function connectionLink(model: string, protocol: number, tool: number) {
  const params = new URLSearchParams({
    protocol: protocols[protocol],
    tool: slugs[tool],
  })
  if (validModelId(model)) params.set('model', model)
  return `/?${params.toString()}#test`
}

export function initialConnection() {
  const params = new URLSearchParams(window.location.search)
  const model = params.get('model') ?? ''
  const protocol = protocols.indexOf(params.get('protocol') ?? '')
  const tool = initialTool()
  if (window.location.hash === '#test' && protocol >= 0) {
    const matching = toolProtocols.indexOf(protocol)
    const suggested = matching < 0 ? slugs.length - 1 : matching
    return {
      model: validModelId(model) ? model : 'YOUR_MODEL_ID',
      protocol,
      tool: slugs.includes(params.get('tool') ?? '') ? tool : suggested,
    }
  }
  return { model: 'YOUR_MODEL_ID', protocol: toolProtocols[tool], tool }
}

export function isConnectionLink(value: string | undefined) {
  if (!value?.startsWith('/?') || !value.endsWith('#test')) return false
  const params = new URLSearchParams(value.slice(2, -5))
  const protocol = protocols.indexOf(params.get('protocol') ?? '')
  const tool = slugs.indexOf(params.get('tool') ?? '')
  const model = params.get('model') ?? ''
  return (
    protocol >= 0 &&
    tool >= 0 &&
    (!model || validModelId(model)) &&
    value === connectionLink(model, protocol, tool)
  )
}
