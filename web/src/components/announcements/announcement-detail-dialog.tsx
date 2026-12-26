import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import {
  AnnouncementDetailContent,
  AnnouncementTypeBadge,
} from '@/components/announcements/announcement-detail-content'
import { Dialog } from '@/components/dialog'
import { ScrollArea } from '@/components/ui/scroll-area'
import { translatedPublication } from '@/lib/platform-news'
import type { Publication } from '@/lib/publications'
import { formatDateTimeObject } from '@/lib/time'

interface AnnouncementDetailModalProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  announcement: Publication | null
  footer?: ReactNode
  emphasized?: boolean
}

export function AnnouncementDetailModal(props: AnnouncementDetailModalProps) {
  const { t, i18n } = useTranslation()
  const announcement =
    props.announcement &&
    translatedPublication(props.announcement, i18n.language)

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      footer={props.footer}
      title={
        announcement?.title ||
        announcement?.summary ||
        t('Announcement Details')
      }
      description={
        <span className='flex flex-wrap items-center gap-2'>
          {announcement && (
            <AnnouncementTypeBadge announcement={announcement} />
          )}
          {props.emphasized && (
            <span className='text-primary text-xs font-semibold'>
              {t('Important announcement')}
            </span>
          )}
          {announcement?.publishDate && (
            <time>
              {formatDateTimeObject(new Date(announcement.publishDate))}
            </time>
          )}
        </span>
      }
      contentClassName='sm:max-w-2xl'
      contentHeight='auto'
      headerClassName='pr-8'
      titleClassName='text-xl leading-tight font-semibold text-balance sm:text-2xl'
      descriptionClassName='pt-1'
      bodyClassName='space-y-4'
      footerClassName='sm:bg-muted/30'
    >
      {announcement && (
        <ScrollArea className='max-h-[min(62vh,600px)] pr-3'>
          <AnnouncementDetailContent
            announcement={announcement}
            showAction={!props.footer}
            showSummary={Boolean(announcement.title)}
          />
        </ScrollArea>
      )}
    </Dialog>
  )
}
