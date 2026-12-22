/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { expect, test, vi } from 'vitest'

import { RankingsHero } from '../components/rankings-hero'
import type { RankingPeriod } from '../types'

function HeroHarness(props: {
  onPeriodChange: (period: RankingPeriod) => void
}) {
  const [period, setPeriod] = useState<RankingPeriod>('week')
  return (
    <RankingsHero
      period={period}
      onPeriodChange={(next) => {
        setPeriod(next)
        props.onPeriodChange(next)
      }}
    />
  )
}

test('ranking period tabs support arrow-key selection and expose the selected state', async () => {
  const onPeriodChange = vi.fn()
  const user = userEvent.setup()
  render(<HeroHarness onPeriodChange={onPeriodChange} />)

  const tablist = screen.getByRole('tablist', { name: 'Period' })
  const week = screen.getByRole('tab', { name: 'Week' })
  const month = screen.getByRole('tab', { name: 'Month' })
  expect(tablist).toContainElement(week)
  expect(week).toHaveAttribute('aria-selected', 'true')
  expect(month).toHaveAttribute('aria-selected', 'false')

  week.focus()
  await user.keyboard('{ArrowRight}')

  expect(onPeriodChange).toHaveBeenCalledWith('month')
  expect(month).toHaveFocus()
  expect(month).toHaveAttribute('aria-selected', 'true')
  expect(week).toHaveAttribute('aria-selected', 'false')
})
