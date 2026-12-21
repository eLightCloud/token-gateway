import { useMediaQuery } from '@/hooks/use-media-query'

export function useInlineParameters() {
  return useMediaQuery('(min-width: 1200px) and (min-height: 720px)')
}
