import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'

import { downloadCsv } from '@/features/usage-logs/lib/export'

import { ModelReport } from '../model-report'

vi.mock('@/features/usage-logs/lib/export', async (importOriginal) => ({
  ...(await importOriginal<
    typeof import('@/features/usage-logs/lib/export')
  >()),
  downloadCsv: vi.fn(),
}))

test('model breakdown, trend and CSV use the same selection and preserve the username on a range change', async () => {
  const user = userEvent.setup()
  const onFilterChange = vi.fn()
  const actions = document.createElement('div')
  const created_at = new Date(2026, 11, 7, 8).getTime() / 1000
  render(
    <ModelReport
      actions={actions}
      loading={false}
      filters={{ username: 'demo' }}
      onFilterChange={onFilterChange}
      data={[
        {
          model_name: 'Alpha',
          created_at,
          count: 5,
          quota: 400,
          token_used: 180,
        },
        {
          model_name: 'Beta',
          created_at,
          count: 11,
          quota: 800,
          token_used: 36,
        },
        {
          model_name: 'Alpha',
          created_at: created_at + 3600,
          count: 7,
          quota: 100,
          token_used: 50,
        },
      ]}
    >
      {null}
    </ModelReport>
  )
  expect(screen.getAllByRole('row')[1]).toHaveTextContent('Beta')
  const select = screen.getByRole('combobox', { name: 'Model' })
  await user.selectOptions(select, 'Alpha')
  expect(screen.getAllByRole('row')).toHaveLength(2)
  expect(screen.getByRole('cell', { name: '12' })).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'View data table' }))
  const trend = within(
    screen.getByRole('table', { name: 'Model request trend' })
  )
  expect(trend.getByRole('cell', { name: '5' })).toBeVisible()
  expect(trend.getByRole('cell', { name: '7' })).toBeVisible()
  await user.click(
    within(actions).getByRole('button', { name: 'Export analysis' })
  )
  expect(downloadCsv).toHaveBeenCalledWith('model-usage.csv', [
    expect.stringContaining('Model'),
    expect.stringContaining('"Alpha","12","230"'),
  ])
  await user.click(screen.getByRole('button', { name: 'Last 7 days' }))
  expect(onFilterChange).toHaveBeenCalledWith(
    expect.objectContaining({ username: 'demo', time_granularity: 'day' })
  )
  expect(select).toHaveValue('')
})
