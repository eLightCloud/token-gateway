import { api } from '@/lib/api'

import { billingReportFormat } from './report-format'

export const reportChangedMessage =
  'The report has changed. Refresh the results before exporting.'

export async function downloadBillingReport(
  url: string,
  signal: AbortSignal,
  original = false
): Promise<void> {
  const response = await api.get<Blob>(url, {
    responseType: 'blob',
    signal,
    disableDuplicate: true,
    skipBusinessError: true,
  })
  const blob = response.data
  if (signal.aborted) return
  if (blob.type.includes('application/json')) {
    const body: { message?: string } = JSON.parse(await blob.text())
    const message =
      body.message || 'Unable to generate the export. Please try again.'
    if (
      message.startsWith('usage snapshot expired') ||
      message.startsWith('usage snapshot changed')
    ) {
      throw new Error(reportChangedMessage)
    }
    throw new Error(message)
  }
  const disposition = response.headers['content-disposition']
  const filename =
    typeof disposition === 'string'
      ? disposition.match(/filename="?([^";]+)"?/i)?.[1]
      : undefined
  if (!filename || !blob.size || !blob.type.includes('text/csv')) {
    throw new Error('Unable to generate the export. Please try again.')
  }
  if (!original) {
    const prefix = await blob.slice(0, 128).text()
    if (signal.aborted) return
    const [key, format] = prefix.trimStart().split(/[,\r\n]/, 2)
    if (key !== '文件格式版本' || format !== billingReportFormat) {
      throw new Error(reportChangedMessage)
    }
  }
  const href = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = href
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(href), 1000)
}
