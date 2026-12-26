import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'

import { AnnouncementsSection } from '../content/announcements-section'
import { HomeContactSection } from '../content/homepage-publishing'

const save = vi.fn()
vi.mock('../hooks/use-update-option', () => ({
  useUpdateOption: () => ({ mutateAsync: save, mutate: save }),
}))

test('publishing an announcement preserves the existing list and saves the new homepage fields together', async () => {
  const user = userEvent.setup()
  const legacy = {
    id: 1,
    content: 'Existing',
    type: 'default',
    publishDate: '2025-01-01T00:00:00Z',
  }
  render(<AnnouncementsSection enabled data={JSON.stringify([legacy])} />)
  await user.click(screen.getByRole('button', { name: 'Add Announcement' }))
  const dialog = within(await screen.findByRole('dialog'))
  fireEvent.change(dialog.getByLabelText('Content'), {
    target: { value: 'News content' },
  })
  fireEvent.change(dialog.getByLabelText('Related model ID'), {
    target: { value: 'team/model' },
  })
  fireEvent.change(dialog.getByLabelText('English content'), {
    target: { value: 'English release' },
  })
  await user.type(dialog.getByLabelText('Announcement title'), 'New launch')
  await user.selectOptions(
    dialog.getByRole('combobox', { name: 'Category' }),
    'model'
  )
  await user.click(dialog.getByRole('switch', { name: 'Featured on homepage' }))
  await user.click(dialog.getByRole('switch', { name: 'Popup reminder' }))
  await user.type(dialog.getByLabelText('Button text'), 'Learn more')
  await user.click(dialog.getByRole('button', { name: 'Add' }))
  expect(
    await dialog.findByText('Enter both button text and URL')
  ).toBeVisible()
  await user.type(dialog.getByLabelText('Button URL'), '/#tools')
  await user.click(dialog.getByRole('button', { name: 'Add' }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  await user.click(screen.getByRole('button', { name: 'Save Settings' }))
  expect(save).toHaveBeenCalledWith({
    key: 'console_setting.announcements',
    value: expect.any(String),
  })
  const saved = JSON.parse(save.mock.lastCall?.[0].value)
  expect(saved[0]).toEqual(legacy)
  expect(saved[1]).toMatchObject({
    content: 'News content',
    title: 'New launch',
    modelId: 'team/model',
    contentEn: 'English release',
    category: 'model',
    featured: true,
    popup: true,
    action: 'Learn more',
    link: '/#tools',
  })
})

test('public contacts are saved separately and strip a leading @', async () => {
  const user = userEvent.setup()
  render(<HomeContactSection value='{}' />)
  await user.type(screen.getByLabelText('Telegram'), '@support_team')
  await user.click(screen.getByRole('button', { name: 'Save contact details' }))
  expect(save).toHaveBeenCalledWith({
    key: 'console_setting.home_contact',
    value: JSON.stringify({ telegram: 'support_team', email: '' }),
  })
})
