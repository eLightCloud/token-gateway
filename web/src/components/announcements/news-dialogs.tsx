import { Search } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { getAnnouncementKey, type Publication } from '@/lib/publications'

import { AnnouncementDetailModal } from './announcement-detail-dialog'
import { readNews } from './news-actions'
import { NewsItem } from './news-item'

export function useNewsDialogs(items: Publication[]) {
  const [archive, setArchive] = useState(false)
  const [selected, setSelected] = useState<string>()
  const [query, setQuery] = useState('')
  const { t } = useTranslation()
  const read = (item: Publication) => {
    readNews([item])
    setSelected(getAnnouncementKey(item))
  }
  const item = items.find((entry) => getAnnouncementKey(entry) === selected)
  const results = archive
    ? items.filter((entry) =>
        [
          entry.title,
          entry.content,
          entry.extra,
          entry.summary,
          entry.titleEn,
          entry.contentEn,
          entry.summaryEn,
          entry.extraEn,
          entry.modelId,
        ]
          .join(' ')
          .toLowerCase()
          .includes(query.trim().toLowerCase())
      )
    : []
  const dialogs = (
    <>
      {archive && (
        <Dialog
          open
          onOpenChange={setArchive}
          title={t('All announcements')}
          contentHeight='auto'
        >
          <div className='relative'>
            <Search className='text-muted-foreground absolute top-3 left-3 size-4' />
            <Input
              type='search'
              className='h-10 pl-9'
              value={query}
              aria-label={t('Search announcements')}
              placeholder={t('Search announcements, models or features')}
              onChange={(e) => setQuery(e.target.value)}
            />
          </div>
          <div
            className='bulletin-list max-h-[56dvh] overflow-auto'
            aria-live='polite'
          >
            {results.map((entry) => (
              <NewsItem
                key={getAnnouncementKey(entry)}
                item={entry}
                layout='compact'
                onRead={read}
              />
            ))}
            {!results.length && (
              <EmptyState
                className='min-h-36'
                title={t('No matching announcements')}
                action={
                  <Button variant='outline' onClick={() => setQuery('')}>
                    {t('Clear search')}
                  </Button>
                }
              />
            )}
          </div>
        </Dialog>
      )}
      {item && (
        <AnnouncementDetailModal
          announcement={item}
          open
          onOpenChange={(next) => {
            if (!next) setSelected(undefined)
          }}
        />
      )}
    </>
  )
  return {
    read,
    dialogs,
    showArchive: () => {
      setQuery('')
      setArchive(true)
    },
  }
}
