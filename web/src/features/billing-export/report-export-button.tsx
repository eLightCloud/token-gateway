import { Download } from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { NativeSelect } from '@/components/ui/native-select'

import { downloadBillingReport, reportChangedMessage } from './download'

export type BillingExportReport = {
  title: string
  description?: string
  file: string
  format?: 'CSV' | 'ZIP'
  range?: string
  url: string
  cutoff?: string
  filters?: string
  status?: string
  refresh?: () => void
  files?: {
    file: string
    url: string
    original?: boolean
    run?: (signal: AbortSignal) => Promise<void>
  }[]
  run?: (signal: AbortSignal) => Promise<void>
  original?: boolean
  timezone?: string
  pinned?: boolean
}

export function BillingExportButton(props: {
  report?: BillingExportReport
  disabled?: boolean
  triggerLabel?: string
  selection?: { editor: ReactNode; onOpen: () => void; invalid: boolean }
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [pending, setPending] = useState(false)
  const [failure, setFailure] = useState<string>()
  const [confirmed, setConfirmed] = useState<BillingExportReport>()
  const [fileIndex, setFileIndex] = useState(0)
  const controller = useRef<AbortController | null>(null)
  useEffect(() => () => controller.current?.abort(), [])
  const stale =
    failure === reportChangedMessage ||
    Boolean(
      confirmed && !confirmed.pinned && confirmed.url !== props.report?.url
    )
  const report = confirmed ?? props.report
  const selected = report?.files?.[fileIndex] ?? report

  function cancel() {
    controller.current?.abort()
    controller.current = null
    setPending(false)
    setFailure(undefined)
  }

  function changeOpen(next: boolean) {
    if (next) {
      setConfirmed(props.selection ? undefined : props.report)
      props.selection?.onOpen()
      setFileIndex(0)
      setFailure(undefined)
    } else {
      cancel()
    }
    setOpen(next)
  }

  async function start() {
    if (
      !report ||
      !selected ||
      controller.current ||
      props.disabled ||
      stale ||
      props.selection?.invalid
    ) {
      return
    }
    const request = new AbortController()
    controller.current = request
    setPending(true)
    setFailure(undefined)
    try {
      const run = selected.run
      if (run) {
        await run(request.signal)
      } else {
        await downloadBillingReport(
          selected.url,
          request.signal,
          selected.original
        )
      }
      if (!request.signal.aborted) {
        toast.success(t('Download started'))
        setOpen(false)
      }
    } catch (error) {
      if (!request.signal.aborted) {
        const message = error instanceof Error ? error.message : ''
        setFailure(
          message || 'Unable to generate the export. Please try again.'
        )
      }
    } finally {
      if (controller.current === request) {
        controller.current = null
        setPending(false)
      }
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={changeOpen}
      title={report?.title ?? t('Export')}
      description={
        report?.description ??
        t('Includes all records matching the applied filters.')
      }
      contentClassName='sm:max-w-lg'
      trigger={
        <Button
          variant='outline'
          size='sm'
          disabled={!props.report || props.disabled}
        >
          <Download data-icon='inline-start' />
          {props.triggerLabel ?? t('Export')}
        </Button>
      }
      footer={
        <>
          <Button
            variant='outline'
            onClick={() => (pending ? cancel() : changeOpen(false))}
          >
            {pending ? t('Cancel export') : t('Back to filters')}
          </Button>
          {stale && report?.refresh ? (
            <Button
              onClick={() => {
                changeOpen(false)
                report.refresh?.()
              }}
            >
              {t('Refresh results')}
            </Button>
          ) : (
            <Button
              disabled={
                pending || stale || props.disabled || props.selection?.invalid
              }
              onClick={() => void start()}
            >
              {failure ? t('Retry') : t('Start export')}
            </Button>
          )}
        </>
      }
    >
      {props.selection ? (
        <fieldset disabled={pending}>{props.selection.editor}</fieldset>
      ) : null}
      <dl className='grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-2 text-sm'>
        <dt className='text-muted-foreground'>{t('File')}</dt>
        <dd>
          {report?.files?.length && report.files.length > 1 ? (
            <NativeSelect
              aria-label={t('File')}
              value={fileIndex}
              disabled={pending}
              onChange={(event) => setFileIndex(Number(event.target.value))}
            >
              {report.files.map((option, index) => (
                <option key={option.url} value={index}>
                  {option.file} · {report.format ?? 'CSV'}
                </option>
              ))}
            </NativeSelect>
          ) : (
            <>
              {selected?.file} · {report?.format ?? 'CSV'}
            </>
          )}
        </dd>
        {report?.range ? (
          <>
            <dt className='text-muted-foreground'>{t('Date range')}</dt>
            <dd>
              {report.range} · {report.timezone ?? t('Beijing Time')}
            </dd>
          </>
        ) : null}
        {report?.filters ? (
          <>
            <dt className='text-muted-foreground'>{t('Filters')}</dt>
            <dd className='break-words'>{report.filters}</dd>
          </>
        ) : null}
        {report?.cutoff ? (
          <>
            <dt className='text-muted-foreground'>{t('Data as of')}</dt>
            <dd>{report.cutoff}</dd>
          </>
        ) : null}
        {report?.status ? (
          <>
            <dt className='text-muted-foreground'>{t('Status')}</dt>
            <dd>{report.status}</dd>
          </>
        ) : null}
      </dl>
      {pending ? (
        <p className='mt-4 text-sm' role='status'>
          {t('Generating file…')}
        </p>
      ) : null}
      {stale || failure ? (
        <p className='text-destructive mt-4 text-sm' role='alert'>
          {t(stale ? reportChangedMessage : (failure ?? ''))}
        </p>
      ) : null}
    </Dialog>
  )
}
