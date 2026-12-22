import { ArrowRight, Megaphone } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { RichContent } from '@/components/rich-content'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { safePublicUrl, type Publication } from '@/lib/publications'
import { cn } from '@/lib/utils'

const categoryKeys = {
  product: 'Product update',
  model: 'New model',
  campaign: 'Promotion',
  maintenance: 'Maintenance notice',
} as const

const typeKeys = {
  ongoing: 'Ongoing',
  success: 'Success',
  warning: 'Warning',
  error: 'Error',
} as const

const typeVariants = {
  error: 'destructive',
  warning: 'warning',
} as const

export function AnnouncementTypeBadge(props: {
  announcement: Publication
  className?: string
}) {
  const { t } = useTranslation()
  const category = props.announcement.category
  const type = props.announcement.type
  const label = category
    ? t(categoryKeys[category])
    : t(typeKeys[type as keyof typeof typeKeys] ?? 'Announcements')
  const variant = typeVariants[type as keyof typeof typeVariants] ?? 'secondary'

  return (
    <Badge variant={variant} className={cn('px-2.5', props.className)}>
      {label}
    </Badge>
  )
}

export function AnnouncementDetailContent(props: {
  announcement: Publication
  showAction?: boolean
}) {
  const { t } = useTranslation()
  const cover = safePublicUrl(props.announcement.cover)
  const actionUrl = safePublicUrl(props.announcement.link)

  return (
    <div className='space-y-5'>
      {cover ? (
        <div className='from-primary/10 via-info/5 to-background relative overflow-hidden rounded-2xl border bg-gradient-to-br'>
          <img
            className='aspect-[16/7] max-h-64 w-full object-cover'
            alt=''
            src={cover}
            referrerPolicy='no-referrer'
          />
        </div>
      ) : (
        <div
          className='from-primary/15 via-info/10 to-background relative flex min-h-24 items-center overflow-hidden rounded-2xl border bg-gradient-to-br px-5 py-4'
          aria-hidden='true'
        >
          <div className='bg-primary text-primary-foreground shadow-primary/20 flex size-11 items-center justify-center rounded-2xl shadow-lg'>
            <Megaphone className='size-5' />
          </div>
          <div className='ml-3'>
            <div className='text-sm font-semibold tracking-[0.16em] uppercase'>
              Lighting
            </div>
            <div className='text-muted-foreground text-xs'>
              {t('Platform announcement')}
            </div>
          </div>
          <Megaphone className='text-primary/10 absolute -right-3 size-28 rotate-[-12deg]' />
        </div>
      )}

      {props.announcement.summary && (
        <p className='text-foreground/85 text-base leading-7 font-medium text-pretty'>
          {props.announcement.summary}
        </p>
      )}

      {props.announcement.content && (
        <RichContent
          breaks
          content={props.announcement.content}
          className='text-foreground/80 leading-7'
        />
      )}

      {props.announcement.extra && (
        <div className='border-primary/20 bg-primary/5 border-l-primary rounded-xl border border-l-2 px-4 py-3'>
          <RichContent
            breaks
            content={props.announcement.extra}
            className='text-muted-foreground text-sm'
          />
        </div>
      )}

      {props.showAction && props.announcement.action && actionUrl && (
        <Button
          role='link'
          size='lg'
          className='mt-1 w-full sm:w-auto'
          render={<a href={actionUrl} />}
        >
          {props.announcement.action}
          <ArrowRight data-icon='inline-end' aria-hidden='true' />
        </Button>
      )}
    </div>
  )
}
