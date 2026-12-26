import { z } from 'zod'

import { categories, safePublicUrl } from '@/lib/publications'

const publicUrl = z
  .string()
  .trim()
  .max(2048)
  .refine(
    (value) => !value || !!safePublicUrl(value),
    'Use HTTPS or a site path starting with /'
  )
export const publicationSchema = z.object({
  modelId: z.string().trim().max(160),
  titleEn: z.string().trim().max(100),
  summaryEn: z.string().trim().max(240),
  contentEn: z.string().trim().max(500),
  actionEn: z.string().trim().max(40),
  extraEn: z.string().trim().max(100),
  title: z.string().trim().max(100),
  summary: z.string().trim().max(240),
  category: z.enum(categories),
  action: z.string().trim().max(40),
  link: publicUrl,
  cover: publicUrl,
  expiresAt: z.string(),
  featured: z.boolean(),
  pinned: z.boolean(),
  popup: z.boolean(),
})
export type Fields = z.infer<typeof publicationSchema>
export const publicationDefaults: Fields = {
  title: '',
  modelId: '',
  titleEn: '',
  summaryEn: '',
  contentEn: '',
  actionEn: '',
  extraEn: '',
  summary: '',
  category: 'product',
  cover: '',
  action: '',
  link: '',
  expiresAt: '',
  featured: false,
  pinned: false,
  popup: false,
}
