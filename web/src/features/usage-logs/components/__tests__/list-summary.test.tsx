import { render, screen } from '@testing-library/react'
import { expect, it } from 'vitest'

import { LOG_TYPE_ENUM } from '../../constants'
import { UsageLogListSummary } from '../usage-log-list-summary'

it('counts common log types against the server-filtered total', () => {
  render(
    <UsageLogListSummary
      logCategory='common'
      rows={[
        { type: LOG_TYPE_ENUM.CONSUME },
        { type: LOG_TYPE_ENUM.ERROR },
        { type: LOG_TYPE_ENUM.REFUND },
        { type: LOG_TYPE_ENUM.TOPUP },
      ]}
      total={104}
    />
  )

  expect(screen.getByText('104')).toBeVisible()
  const page = screen.getByRole('group', { name: 'On this page' })
  expect(page).toHaveTextContent('On this page 4')
  expect(page).toHaveTextContent('Consume 1')
  expect(page).toHaveTextContent('Error 1')
  expect(page).toHaveTextContent('Refund 1')
})

it.each(['drawing', 'task'] as const)(
  'counts %s statuses without inventing a cursor total',
  (logCategory) => {
    render(
      <UsageLogListSummary
        logCategory={logCategory}
        rows={[
          { status: 'SUCCESS' },
          { status: 'FAILURE' },
          { status: 'IN_PROGRESS' },
          { status: 'QUEUED' },
        ]}
      />
    )

    expect(screen.queryByText('Matching results')).not.toBeInTheDocument()
    const page = screen.getByRole('group', { name: 'On this page' })
    expect(page).toHaveTextContent('On this page 4')
    expect(page).toHaveTextContent('Success 1')
    expect(page).toHaveTextContent('Failed 1')
    expect(page).toHaveTextContent('In Progress 1')
  }
)
