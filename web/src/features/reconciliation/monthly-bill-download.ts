import { api } from '@/lib/api'
import { createServerError } from '@/lib/server-error-message'

const invalidExport = 'Unable to generate the export. Please try again.'

export async function downloadMonthlyBill(
  url: string,
  signal: AbortSignal
): Promise<void> {
  const response = await api.get<Blob>(url, {
    signal,
    responseType: 'blob',
    timeout: 0,
    disableDuplicate: true,
    skipBusinessError: true,
  })
  signal.throwIfAborted()
  const blob = response.data
  if (blob.type.includes('application/json')) {
    throw createServerError(JSON.parse(await blob.text()), invalidExport)
  }

  const disposition = response.headers['content-disposition']
  if (
    typeof disposition !== 'string' ||
    blob.type !== 'application/zip' ||
    blob.size < 22
  ) {
    throw new Error(invalidExport)
  }
  const encoded = disposition.match(/filename\*=UTF-8''([^;]+)/i)?.[1]
  const filename = encoded
    ? decodeURIComponent(encoded)
    : disposition.match(/filename="?([^";]+)"?/i)?.[1]
  // The server streams a ZIP without an archive comment. A failed stream
  // can still have an HTTP 200, but cannot have the final directory record.
  const end = new DataView(await blob.slice(-22).arrayBuffer())
  signal.throwIfAborted()
  if (
    !filename ||
    !/^[^/\\]+\.zip$/i.test(filename) ||
    end.getUint32(0) !== 0x504b0506 ||
    end.getUint16(20) !== 0
  ) {
    throw new Error(invalidExport)
  }

  const href = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = href
  link.download = filename
  try {
    document.body.appendChild(link)
    link.click()
  } finally {
    link.remove()
    window.setTimeout(() => URL.revokeObjectURL(href), 1000)
  }
}
