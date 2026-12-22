import { render, screen } from '@testing-library/react'
import { expect, it } from 'vitest'

import type { Deployment, Vendor } from '../../types'
import { DeploymentListSummary } from '../deployment-list-summary'
import { VendorListSummary } from '../vendor-list-summary'

const vendor: Vendor = {
  id: 1,
  name: 'Vendor',
  status: 1,
  created_time: 0,
  updated_time: 0,
}

it('uses the server total and counts linked vendors on the current page', () => {
  render(
    <VendorListSummary
      rows={[
        { ...vendor, id: 1, model_count: 3 },
        { ...vendor, id: 2, model_count: 0 },
        { ...vendor, id: 3 },
      ]}
      total={27}
    />
  )

  expect(screen.getByText('27')).toBeVisible()
  const page = screen.getByRole('group', { name: 'On this page' })
  expect(page).toHaveTextContent('On this page 3')
  expect(page).toHaveTextContent('With linked models 1')
  expect(page).toHaveTextContent('Without linked models 2')
})

it('normalizes deployment statuses without treating page counts as the total', () => {
  const deployment: Deployment = { id: 'deployment-1' }
  render(
    <DeploymentListSummary
      rows={[
        { ...deployment, id: 'running', status: ' Running ' },
        { ...deployment, id: 'completed', status: 'COMPLETED' },
        { ...deployment, id: 'failed', status: 'failed' },
        { ...deployment, id: 'error', status: 'error' },
      ]}
    />
  )

  expect(screen.queryByText('Matching results')).not.toBeInTheDocument()
  const page = screen.getByRole('group', { name: 'On this page' })
  expect(page).toHaveTextContent('On this page 4')
  expect(page).toHaveTextContent('Running 1')
  expect(page).toHaveTextContent('Completed 1')
  expect(page).toHaveTextContent('Failed 2')
})
