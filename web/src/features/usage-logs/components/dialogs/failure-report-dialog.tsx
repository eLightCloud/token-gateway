import { useQuery } from '@tanstack/react-query'
import { isAxiosError } from 'axios'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { formatNumber } from '@/lib/format'

type ReportPart = {
  direction: string
  attempt?: number
  channel?: number
  http_status?: number
  media_type?: string
  status: string
  length: number
  offset: number
  omitted?: number
  head?: number
  messages?: { length: number; kind: number }[]
}

type Report = {
  id: string
  task_id?: string
  reasons?: string[]
  attempts?: { number: number; channel: number; error_code?: string }[]
  parts: ReportPart[]
}

const requestOptions = {
  skipErrorHandler: true,
  skipBusinessError: true,
  disableDuplicate: true,
} as const

export function FailureReportDialog(props: { requestId?: string }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  return (
    <Dialog
      open={open}
      onOpenChange={setOpen}
      title={t('Failure report')}
      trigger={
        <Button variant='outline' size='sm'>
          {t('Failure report')}
        </Button>
      }
    >
      {open && <ReportContents requestId={props.requestId} />}
    </Dialog>
  )
}

function ReportContents(props: { requestId?: string; at?: number }) {
  const { t } = useTranslation()
  const [id, setId] = useState(props.requestId ?? '')
  const [draft, setDraft] = useState('')
  const reportUrl = `/api/failure-reports/${encodeURIComponent(id)}`
  const report = useQuery({
    queryKey: ['failure-report', id],
    meta: { errorToast: false },
    queryFn: async ({ signal }) =>
      (
        await api.get<Report>(reportUrl, {
          ...requestOptions,
          signal,
        })
      ).data,
    enabled: Boolean(id),
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  })
  const archiveId = report.data?.id ?? id
  const directions: Record<string, string> = {
    client_request: t('Client to gateway'),
    upstream_request: t('Gateway to upstream'),
    upstream_response: t('Upstream to gateway'),
    client_response: t('Gateway to client'),
  }
  const statuses: Record<string, string> = {
    captured: t('Available'),
    truncated: t('Truncated'),
    media_skipped: t('Media skipped'),
    unclassified: t('Unclassified body'),
    budget_exceeded: t('Capture limit reached'),
    no_body: t('No body'),
    not_observed: t('No exchange observed'),
    not_read: t('Body not read'),
    read_failed: t('Body read failed'),
    not_written: t('Body not written'),
    not_dispatched: t('No upstream dispatch'),
    not_received: t('No upstream response'),
    constructed: t('Request constructed'),
    sent: t('Request sent'),
    send_failed: t('Upstream send failed'),
  }
  const reasons: Record<string, string> = {
    capture_limit: t('Capture limit reached'),
    client_disconnected: t('Connection closed'),
    client_request_read_failed: t('Body read failed'),
    client_write_failed: t('Client response could not be sent'),
    gateway_panic: t('Gateway request failed'),
    http_error: t('Request failed'),
    relay_attempt_failed: t('Upstream request failed'),
    relay_response_error: t('Gateway request failed'),
    scanner_error: t('Upstream stream interrupted'),
    stream_failed: t('Upstream stream interrupted'),
    stream_incomplete: t('Upstream stream interrupted'),
    task_failed: t('Task failed'),
    timeout: t('Upstream request timed out'),
    upstream_connection_failed: t('Upstream request failed'),
    upstream_http_error: t('Upstream request failed'),
    upstream_request_read_failed: t('Body read failed'),
    upstream_response_read_failed: t('Body read failed'),
    upstream_transport_failed: t('Upstream request failed'),
    upstream_write_failed: t('Upstream send failed'),
    websocket_closed: t('Connection closed'),
    websocket_control_failed: t('WebSocket control request failed'),
    websocket_control_rejected: t('WebSocket control request failed'),
    websocket_rejected: t('WebSocket request rejected'),
    websocket_response_failed: t('Upstream request failed'),
  }
  const reasonLabels = [
    ...new Set(
      report.data?.reasons?.map(
        (reason) => reasons[reason] ?? t('Request failed')
      )
    ),
  ]
  return (
    <div className='space-y-3'>
      {props.requestId ? null : (
        <form
          className='flex gap-2'
          onSubmit={(event) => {
            event.preventDefault()
            const submittedId = draft.trim()
            if (!submittedId) return
            if (submittedId === id) {
              void report.refetch({ cancelRefetch: false })
            } else {
              setId(submittedId)
            }
          }}
        >
          <Input
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
            aria-label={t('Request ID')}
            placeholder={t('Request ID')}
            maxLength={80}
            required
          />
          <Button type='submit'>{t('Search')}</Button>
        </form>
      )}
      {report.isFetching && <p role='status'>{t('Loading...')}</p>}
      {report.isError && !report.isFetching && (
        <div role='status'>
          <ErrorState
            className='min-h-0'
            title={
              isAxiosError(report.error) &&
              report.error.response?.status === 404
                ? t('No report available')
                : t('Failure report unavailable')
            }
            onRetry={() => void report.refetch({ cancelRefetch: false })}
          />
        </div>
      )}
      {report.data?.id && (
        <CopyButton value={report.data.id}>{report.data.id}</CopyButton>
      )}
      {report.data?.task_id && (
        <p>
          {t('Task ID')} {report.data.task_id}
        </p>
      )}
      {reasonLabels.length ? (
        <p className='text-muted-foreground text-xs'>
          {reasonLabels.join(' · ')}
        </p>
      ) : null}
      {report.data?.attempts?.map((attempt) => (
        <p key={attempt.number} className='text-muted-foreground text-xs'>
          {t('Attempt {{number}}', { number: attempt.number })} · #
          {attempt.channel} ·{' '}
          {attempt.error_code
            ? `${t('Failed')} (${attempt.error_code})`
            : t('Success')}
        </p>
      ))}
      {report.data?.parts.map((part, index) => (
        <PartView
          key={`${archiveId}-${part.attempt}-${part.direction}-${part.offset}-${part.media_type}`}
          part={part}
          index={index}
          url={`/api/failure-reports/${encodeURIComponent(archiveId)}`}
          title={directions[part.direction]}
          status={statuses[part.status]}
        />
      ))}
    </div>
  )
}

function PartView(props: {
  part: ReportPart
  index: number
  url: string
  title: string
  status: string
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const heading = [
    props.title,
    props.part.attempt &&
      t('Attempt {{number}}', {
        number: formatNumber(props.part.attempt, locale),
      }),
    props.part.channel && `#${props.part.channel}`,
  ]
    .filter(Boolean)
    .join(' · ')
  const [open, setOpen] = useState(false)
  const [raw, setRaw] = useState(false)
  const [downloading, setDownloading] = useState(false)
  const preview = useQuery({
    queryKey: ['failure-report-preview', props.url, props.index, raw],
    meta: { errorToast: false },
    queryFn: async ({ signal }) => {
      const response = await api.get<ArrayBuffer>(props.url, {
        ...requestOptions,
        responseType: 'arraybuffer',
        signal,
        params: { part: props.index, raw: raw ? 1 : undefined },
      })
      return response.status === 204 ? null : response.data
    },
    enabled: open,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  })
  async function download() {
    setDownloading(true)
    try {
      const response = await api.get<Blob>(props.url, {
        ...requestOptions,
        responseType: 'blob',
        params: { part: props.index, download: 1 },
      })
      const href = URL.createObjectURL(response.data)
      const link = document.createElement('a')
      link.href = href
      link.download = 'failure-report.txt'
      link.click()
      window.setTimeout(() => URL.revokeObjectURL(href), 1000)
    } catch {
      toast.error(t('Failure report unavailable'))
    } finally {
      setDownloading(false)
    }
  }

  return (
    <section aria-label={heading} className='space-y-2 rounded-md border p-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div>
          <h3 className='text-sm font-medium'>{heading}</h3>
          <p className='text-muted-foreground text-xs'>
            {[props.status, props.part.http_status].filter(Boolean).join(' · ')}
          </p>
        </div>
        {props.part.length > 0 && (
          <Button
            variant='ghost'
            size='sm'
            aria-expanded={open}
            onClick={() => {
              setOpen(!open)
              setRaw(false)
            }}
          >
            {open ? t('Close') : t('View')}
          </Button>
        )}
      </div>
      {open && (
        <>
          {preview.isFetching && <p role='status'>{t('Loading...')}</p>}
          {preview.isError && (
            <p role='status'>{t('Failure report unavailable')}</p>
          )}
          <div className='flex flex-wrap gap-2'>
            <Button variant='outline' size='sm' onClick={() => setRaw(!raw)}>
              {raw ? t('Redacted preview') : t('View original')}
            </Button>
            <Button
              variant='outline'
              size='sm'
              disabled={downloading}
              onClick={() => void download()}
            >
              {t('Download original')}
            </Button>
          </div>
          {preview.data === null && (
            <p role='status'>{t('No redacted preview available')}</p>
          )}
          {preview.data &&
            (raw ? (
              <ReportBody part={props.part} bytes={preview.data} />
            ) : (
              <pre className='bg-muted/30 max-h-80 overflow-auto rounded-md p-3 text-xs whitespace-pre-wrap'>
                {new TextDecoder().decode(preview.data)}
              </pre>
            ))}
        </>
      )}
    </section>
  )
}

function ReportBody(props: { part: ReportPart; bytes: ArrayBuffer }) {
  const { t } = useTranslation()
  const chunks = useMemo(() => {
    const decoder = new TextDecoder('utf-8', { ignoreBOM: true })
    let lengths = [props.bytes.byteLength]
    if (props.part.messages?.length) {
      lengths = props.part.messages.map(({ length }) => length)
    } else if (props.part.head) {
      lengths = [props.part.head, props.bytes.byteLength - props.part.head]
    }
    let offset = 0
    return lengths.map((length) => {
      const text = decoder.decode(new Uint8Array(props.bytes, offset, length))
      const chunk = {
        offset,
        text,
      }
      offset += length
      return chunk
    })
  }, [props.bytes, props.part])
  return (
    <div className='max-h-80 space-y-2 overflow-auto'>
      {props.part.omitted ? (
        <p className='text-muted-foreground text-xs'>
          {t('Report contains only part of the observed body')}
        </p>
      ) : null}
      {chunks.map((chunk) => (
        <pre
          key={chunk.offset}
          className='bg-muted overflow-auto rounded p-2 text-xs break-all whitespace-pre-wrap'
        >
          {chunk.text}
        </pre>
      ))}
    </div>
  )
}
