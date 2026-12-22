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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test, vi } from 'vitest'

import {
  createWaffoPancakePair,
  listWaffoPancakeCatalog,
} from '../waffo-pancake-api'
import { WaffoPancakeSettingsSection } from '../waffo-pancake-settings-section'

vi.mock('../waffo-pancake-api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../waffo-pancake-api')>()),
  createWaffoPancakePair: vi.fn(),
  listWaffoPancakeCatalog: vi.fn(),
}))

const credentials = {
  WaffoPancakeMerchantID: 'MER_saved',
  WaffoPancakePrivateKey: '',
  WaffoPancakeReturnURL: '',
}

function renderSection() {
  return render(
    <WaffoPancakeSettingsSection
      defaultValues={credentials}
      values={credentials}
      onValueChange={vi.fn()}
      selectedBinding={{ storeID: '', productID: '' }}
      savedBinding={{ storeID: '', productID: '' }}
      onSelectedBindingChange={vi.fn()}
    />
  )
}

async function findCreateButton() {
  const button = await screen.findByRole('button', {
    name: /Create new-api-store \+ new-api-charge-product/,
  })
  await waitFor(() => expect(button).toBeEnabled())
  return button
}

beforeEach(() => {
  vi.mocked(listWaffoPancakeCatalog).mockResolvedValue({
    message: 'success',
    data: { stores: [] },
  })
  vi.mocked(createWaffoPancakePair).mockResolvedValue({
    message: 'success',
    data: {
      store_id: 'store_new',
      store_name: 'New store',
      product_id: 'product_new',
      product_name: 'New product',
    },
  })
})

test('Escape cancels an empty-return-URL confirmation without creating a pair and returns focus', async () => {
  const user = userEvent.setup()
  renderSection()
  const createButton = await findCreateButton()

  await user.click(createButton)
  expect(
    await screen.findByRole('alertdialog', { name: 'Confirm' })
  ).toBeVisible()
  await user.keyboard('{Escape}')

  await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
  expect(createWaffoPancakePair).not.toHaveBeenCalled()
  expect(createButton).toHaveFocus()
})

test('confirming pair creation preserves persisted-credential fallback and the empty return URL', async () => {
  const user = userEvent.setup()
  renderSection()
  await user.click(await findCreateButton())
  const dialog = await screen.findByRole('alertdialog', { name: 'Confirm' })

  expect(createWaffoPancakePair).not.toHaveBeenCalled()
  await user.click(within(dialog).getByRole('button', { name: 'Create' }))

  await waitFor(() =>
    expect(createWaffoPancakePair).toHaveBeenCalledWith({
      merchantID: '',
      privateKey: '',
      returnURL: '',
    })
  )
})
