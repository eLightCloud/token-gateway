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
import { z } from 'zod'

const formats = {
  Image: [
    'image/jpeg',
    'image/png',
    'image/webp',
    'image/bmp',
    'image/tiff',
    'image/gif',
    'image/heic',
    'image/heif',
  ],
  Video: ['video/mp4', 'video/quicktime', 'video/mov'],
  Audio: ['audio/mpeg', 'audio/mp3', 'audio/wav', 'audio/x-wav'],
}
export type AssetType = keyof typeof formats
export const acceptedTypes = Object.values(formats).flat().join(',')
const maxBytes = { Image: (30 << 20) - 1, Video: 50 << 20, Audio: 15 << 20 }

export function mediaType(mime: string): AssetType | undefined {
  const type = mime.split(';')[0].toLowerCase()
  if (formats.Image.includes(type)) return 'Image'
  if (formats.Video.includes(type)) return 'Video'
  if (formats.Audio.includes(type)) return 'Audio'
}

export function assetName(t: TFunction) {
  return z
    .string()
    .trim()
    .refine(
      (value) => new TextEncoder().encode(value).length <= 65535,
      t('Asset name is too long')
    )
}

export function uploadSchema(t: TFunction) {
  return z.object({
    token: z.string().min(1, t('Select an API key')),
    model: z.string().min(1, t('Select a model')),
    name: assetName(t),
    file: z.file({ error: t('Choose a file') }).transform((file, ctx) => {
      const type = mediaType(file.type)
      if (!type || !file.size || file.size > maxBytes[type]) {
        ctx.addIssue({
          code: 'custom',
          message: t('Check the file format and size.'),
        })
        return z.NEVER
      }
      return { file, type }
    }),
  })
}

export type UploadInput = z.output<ReturnType<typeof uploadSchema>>
