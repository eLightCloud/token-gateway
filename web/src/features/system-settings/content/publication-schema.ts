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
