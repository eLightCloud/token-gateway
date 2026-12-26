import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { buttonVariants } from '@/components/ui/button'
import { protocols } from '@/features/home/components/portal/connection'

import { ENDPOINT_TYPES } from '../constants'
import { catalogCategory } from '../lib/catalog-categories'
import { getCatalogEndpointTypes } from '../lib/catalog-endpoints'
import type { PricingModel } from '../types'

const supportedTypes = [
  ENDPOINT_TYPES.OPENAI,
  ENDPOINT_TYPES.OPENAI_RESPONSE,
  ENDPOINT_TYPES.ANTHROPIC,
  ENDPOINT_TYPES.GEMINI,
]

export function CatalogConnectionLinks({ model }: { model: PricingModel }) {
  const { t } = useTranslation()
  const types = getCatalogEndpointTypes(model)
  const available = protocols.filter((_, index) =>
    types.includes(supportedTypes[index])
  )
  if (
    !available.length ||
    !['text', 'multimodal'].includes(catalogCategory(model))
  ) {
    return null
  }
  return (
    <div className='flex flex-wrap gap-2'>
      {available.map((protocol) => {
        const params = new URLSearchParams({
          model: model.model_name,
          protocol,
        })
        return (
          <a
            key={protocol}
            className={buttonVariants({ variant: 'outline' })}
            href={`/?${params}#test`}
          >
            {t('Connection tests')} · {protocol}
            <ArrowRight />
          </a>
        )
      })}
    </div>
  )
}
