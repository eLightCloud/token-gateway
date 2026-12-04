/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { TFunction } from 'i18next'
import type { RefinementCtx } from 'zod'

import type { TaskPluginOption } from '../api'
import type { ChannelFormValues } from './channel-form'

export const VIDEO_GENERATION_SUPPLIERS = [
  'volcengine',
  'byteplus',
  'runyyitd',
] as const

export type VideoEnhanceConfig = {
  enabled: boolean
  supplier: '' | (typeof VIDEO_GENERATION_SUPPLIERS)[number]
}

export function videoGenerationSupplierLabel(
  supplier: VideoEnhanceConfig['supplier'],
  t: TFunction
): string {
  if (supplier === 'volcengine') return t('Volcengine official')
  if (supplier === 'byteplus') return t('BytePlus')
  return supplier
}

export function seedanceIncompatibleModels(plugins: TaskPluginOption[]) {
  const excluded = new Set(
    plugins.flatMap((plugin) => plugin.models.map((name) => name.toLowerCase()))
  )
  const doubao = plugins.find((plugin) => plugin.key === 'doubao')
  const claim = doubao?.protocols?.find((item) => item.name === 'openai_video')
  if (doubao && claim) {
    for (const name of claim.models?.length ? claim.models : doubao.models) {
      excluded.delete(name.toLowerCase())
    }
  }
  return excluded
}

export function projectSeedanceModels(
  models: readonly string[],
  mapping?: string,
  incompatible?: ReadonlySet<string>
) {
  const bases: string[] = []
  let invalidMapping = false
  let targets = new Map<string, string>()
  if (mapping?.trim()) {
    try {
      const parsed: unknown = JSON.parse(mapping)
      if (
        !parsed ||
        typeof parsed !== 'object' ||
        Array.isArray(parsed) ||
        !Object.values(parsed).every((value) => typeof value === 'string')
      ) {
        return { bases, invalidMapping: true }
      }
      targets = new Map(Object.entries(parsed))
    } catch {
      return { bases, invalidMapping: true }
    }
  }
  for (const name of new Set(models.map((item) => item.trim()))) {
    const publicName = name.toLowerCase()
    if (!publicName || publicName.endsWith('-enhance')) continue
    const seen = new Set<string>()
    let target = name
    while (!seen.has(target)) {
      const next = targets.get(target)
      if (!next || next === target) break
      seen.add(target)
      target = next
    }
    if (seen.has(target)) {
      if (publicName.includes('seedance')) invalidMapping = true
      continue
    }
    const terminal = target.toLowerCase()
    if (
      terminal.endsWith('-enhance') ||
      !(publicName.includes('seedance') || terminal.includes('seedance'))
    ) {
      continue
    }
    if (incompatible?.has(publicName) || incompatible?.has(terminal)) {
      invalidMapping = true
      continue
    }
    bases.push(name)
  }
  return { bases, invalidMapping }
}

export function readVideoEnhanceConfig(value: unknown): VideoEnhanceConfig {
  const config = value && typeof value === 'object' ? value : {}
  const enabled = 'enabled' in config && config.enabled === true
  const supplier = 'supplier' in config ? config.supplier : ''
  return {
    enabled,
    supplier:
      VIDEO_GENERATION_SUPPLIERS.find((value) => value === supplier) ?? '',
  }
}

// Only base models are selectable or prefilled. Existing independent models
// with the same suffix still belong to their original plugin.
export function seedanceSourceChoices(
  models: readonly string[],
  mapping?: string
) {
  const bases = new Set(projectSeedanceModels(models, mapping).bases)
  return models.filter((name) => {
    const base = name.replace(/(?:-enhance)+$/i, '')
    return (
      name === base ||
      (!base.toLowerCase().includes('seedance') && !bases.has(base))
    )
  })
}

export function videoEnhanceChannelSupported(
  type: number,
  pluginKey?: string,
  extensionKeys?: string[]
) {
  return (
    type === 54 ||
    type === 45 ||
    ((type === 61 || type === 60) &&
      (pluginKey === 'doubao' || extensionKeys?.includes('doubao') === true))
  )
}

export function validateVideoEnhanceChannel(
  data: Pick<
    ChannelFormValues,
    | 'type'
    | 'task_plugin_key'
    | 'task_extend_plugin_keys'
    | 'video_enhance'
    | 'video_upstream_protocol'
    | 'models'
    | 'model_mapping'
  >,
  ctx: RefinementCtx,
  incompatible?: ReadonlySet<string>
) {
  if (
    !videoEnhanceChannelSupported(
      data.type,
      data.task_plugin_key,
      data.task_extend_plugin_keys
    )
  ) {
    return
  }
  const projection = projectSeedanceModels(
    data.models.split(','),
    data.model_mapping,
    incompatible
  )
  if (projection.invalidMapping) {
    ctx.addIssue({
      code: 'custom',
      path: ['model_mapping'],
      message:
        'Check the Seedance model mapping for cycles or incompatible target models.',
    })
  }
  if (
    projection.bases.length &&
    data.video_upstream_protocol === 'openai_video'
  ) {
    ctx.addIssue({
      code: 'custom',
      path: ['video_upstream_protocol'],
      message: 'Seedance video generation requires the ModelArk V3 protocol',
    })
  }
  if (!data.video_enhance?.enabled) return
  if (!data.video_enhance.supplier) {
    ctx.addIssue({
      code: 'custom',
      path: ['video_enhance', 'supplier'],
      message:
        "Select this channel's video generation supplier before enabling enhancement.",
    })
  }
  if (
    projection.bases.length === 0 &&
    (data.video_enhance.supplier === 'volcengine' ||
      data.video_enhance.supplier === 'byteplus') &&
    data.video_upstream_protocol === 'openai_video'
  ) {
    ctx.addIssue({
      code: 'custom',
      path: ['video_upstream_protocol'],
      message:
        'This video generation supplier requires the Ark protocol for enhancement.',
    })
  }
}
