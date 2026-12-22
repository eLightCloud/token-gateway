import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterAll, beforeAll, expect, it, vi } from 'vitest'

import { copyToClipboard } from '@/lib/copy-to-clipboard'

import { AudioPreviewDialog } from '../audio-preview-dialog'

vi.mock('@/lib/copy-to-clipboard', () => ({ copyToClipboard: vi.fn() }))

const getAnimationsDescriptor = Object.getOwnPropertyDescriptor(
  HTMLElement.prototype,
  'getAnimations'
)
beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, 'getAnimations', {
    configurable: true,
    value: () => [],
  })
})
afterAll(() => {
  if (getAnimationsDescriptor) {
    Object.defineProperty(
      HTMLElement.prototype,
      'getAnimations',
      getAnimationsDescriptor
    )
  } else {
    Reflect.deleteProperty(HTMLElement.prototype, 'getAnimations')
  }
})

it('copies an unavailable audio URL and reports clipboard success and failure', async () => {
  const audioUrl = 'https://cdn.example.com/audio/clip-1.mp3'
  vi.mocked(copyToClipboard)
    .mockResolvedValueOnce(true)
    .mockResolvedValueOnce(false)
  const success = vi.spyOn(toast, 'success')
  const failure = vi.spyOn(toast, 'error')
  const user = userEvent.setup()
  render(
    <AudioPreviewDialog
      open
      onOpenChange={vi.fn()}
      clips={[{ clip_id: 'clip-1', title: 'Clip', audio_url: audioUrl }]}
    />
  )

  const audio = document.querySelector('audio')
  if (!audio) throw new Error('Expected the audio preview element')
  fireEvent.error(audio)
  const copy = await screen.findByRole('button', { name: 'Copy Link' })

  await user.click(copy)
  await waitFor(() =>
    expect(copyToClipboard).toHaveBeenLastCalledWith(audioUrl)
  )
  expect(success).toHaveBeenCalledWith('Copied to clipboard')

  await user.click(copy)
  await waitFor(() =>
    expect(failure).toHaveBeenCalledWith('Failed to copy to clipboard')
  )
})
