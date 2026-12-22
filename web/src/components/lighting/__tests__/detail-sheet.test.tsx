import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'

import { DetailSheet } from '../detail-sheet'

test('detail sheets expose visible descriptions, header actions and a flush scrolling body', async () => {
  const onOpenChange = vi.fn()
  const user = userEvent.setup()
  render(
    <DetailSheet
      open
      onOpenChange={onOpenChange}
      title='Request details'
      description='Visible request context'
      descriptionVisible
      flush
      headerActions={<button type='button'>Export</button>}
      footer={<button type='button'>Done</button>}
    >
      <p>Detail body</p>
    </DetailSheet>
  )

  expect(screen.getByRole('heading', { name: 'Request details' })).toBeVisible()
  expect(screen.getByText('Visible request context')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Export' })).toBeEnabled()
  expect(screen.getByText('Detail body').closest('section')).toHaveAttribute(
    'data-flush',
    'true'
  )
  expect(screen.getByRole('button', { name: 'Done' })).toBeEnabled()

  await user.click(screen.getByRole('button', { name: 'Close' }))
  expect(onOpenChange).toHaveBeenCalledWith(false, expect.anything())
})
