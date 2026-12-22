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
import { expect, test, vi } from 'vitest'

import { ModelCharts } from '../model-charts'

vi.mock('@visactor/react-vchart', () => ({
  VChart: () => <div data-testid='model-chart' />,
}))

vi.mock('@visactor/vchart', () => ({
  ThemeManager: { setCurrentTheme: vi.fn() },
}))

vi.mock('@/context/theme-provider', () => ({
  useTheme: () => ({ resolvedTheme: 'light' }),
}))

vi.mock('@/context/theme-customization-provider', () => ({
  useThemeCustomization: () => ({
    customization: { preset: 'default', radius: 'default' },
  }),
}))

vi.mock('@/features/dashboard/lib', () => ({
  processChartData: () => ({
    spec_model_line: { type: 'line' },
    spec_pie: { type: 'pie' },
    spec_rank_bar: { type: 'bar' },
    totalCountDisplay: '0',
  }),
}))

vi.mock('@/lib/theme-radius', () => ({
  useThemeRadiusPx: () => 8,
}))

vi.mock('@/lib/vchart', () => ({ VCHART_OPTION: {} }))

test('arrow keys move chart-tab focus and Enter selects the focused chart', async () => {
  const user = userEvent.setup()
  render(<ModelCharts data={[]} />)
  const trend = screen.getByRole('tab', { name: 'Call Trend' })
  const distribution = screen.getByRole('tab', {
    name: 'Call Count Distribution',
  })

  trend.focus()
  await user.keyboard('{ArrowRight}')

  expect(distribution).toHaveFocus()
  await user.keyboard('{Enter}')

  expect(distribution).toHaveAttribute('aria-selected', 'true')
  expect(trend).toHaveAttribute('aria-selected', 'false')
})
