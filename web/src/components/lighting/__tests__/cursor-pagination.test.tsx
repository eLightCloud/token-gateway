import { fireEvent, render, screen } from '@testing-library/react'
import { expect, test, vi } from 'vitest'

import { CursorPagination } from '../cursor-pagination'

test('cursor controls expose their navigation direction and respect boundaries', () => {
  const onPrevious = vi.fn()
  const onNext = vi.fn()
  const { rerender } = render(
    <CursorPagination
      canGoBack={false}
      canGoNext
      onPrevious={onPrevious}
      onNext={onNext}
    />
  )

  const previous = screen.getByRole('button', { name: 'Previous' })
  const next = screen.getByRole('button', { name: 'Next' })
  expect(previous).toBeDisabled()
  expect(next).toHaveClass('max-sm:h-11')
  fireEvent.click(next)
  expect(onNext).toHaveBeenCalledOnce()

  rerender(
    <CursorPagination
      canGoBack
      canGoNext={false}
      onPrevious={onPrevious}
      onNext={onNext}
    />
  )
  expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled()
  fireEvent.click(screen.getByRole('button', { name: 'Previous' }))
  expect(onPrevious).toHaveBeenCalledOnce()
})

test('busy pagination prevents duplicate navigation and refresh actions', () => {
  render(
    <CursorPagination
      canGoBack
      canGoNext
      busy
      onPrevious={vi.fn()}
      onNext={vi.fn()}
      onRefresh={vi.fn()}
    />
  )

  for (const name of ['Refresh latest', 'Previous', 'Next']) {
    expect(screen.getByRole('button', { name })).toBeDisabled()
  }
})

test('numbered status stays readable without changing cursor ownership', () => {
  render(
    <CursorPagination
      canGoBack
      canGoNext={false}
      onPrevious={vi.fn()}
      onNext={vi.fn()}
      status='Page 2 / 4'
    />
  )

  expect(screen.getByText('Page 2 / 4')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Previous' })).toBeEnabled()
  expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled()
})

test('first-page mode preserves cursor ownership without adding a previous action', () => {
  const onFirst = vi.fn()
  render(
    <CursorPagination
      canGoBack
      canGoNext={false}
      onFirst={onFirst}
      onNext={vi.fn()}
      nextLabel='Next page'
    />
  )

  expect(screen.queryByRole('button', { name: 'Previous' })).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'First page' }))
  expect(onFirst).toHaveBeenCalledOnce()
  expect(screen.getByRole('button', { name: 'Next page' })).toBeDisabled()
})
