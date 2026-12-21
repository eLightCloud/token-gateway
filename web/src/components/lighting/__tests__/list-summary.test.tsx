import { render, screen, within } from '@testing-library/react'
import { test, expect } from 'vitest'

import { ListSummary } from '../list-summary'

test('only the loaded page is broken down and stale results disappear during page changes', () => {
  const metrics = [
    {
      label: 'Enabled',
      tone: 'positive' as const,
      matches: (enabled: boolean) => enabled,
    },
  ]
  const { rerender } = render(
    <ListSummary rows={[true, false, true]} total={1200} metrics={metrics} />
  )
  const page = within(screen.getByRole('group', { name: 'On this page' }))
  expect(screen.getByText('1,200')).toBeVisible()
  expect(page.getByText('3')).toBeVisible()
  expect(page.getByText('2')).toBeVisible()
  rerender(<ListSummary rows={[true]} pending total={1200} metrics={metrics} />)
  expect(screen.queryByText('1,200')).toBeNull()
  rerender(<ListSummary rows={[]} total={0} metrics={metrics} />)
  expect(screen.queryByRole('group')).toBeNull()
})
test('cursor lists omit a total and still report zero matching rows on the page', () => {
  render(
    <ListSummary
      rows={[false]}
      metrics={[
        { label: 'Enabled', tone: 'positive', matches: (item) => item },
      ]}
    />
  )
  expect(screen.queryByText('Matching results')).toBeNull()
  expect(screen.getByText('0')).toBeVisible()
})
