import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { RuleEditorDialog } from '../rule-editor-dialog'

async function openAdvancedSettings() {
  const user = userEvent.setup()
  render(
    <RuleEditorDialog
      open
      rule={null}
      onOpenChange={vi.fn()}
      onSave={vi.fn()}
    />
  )
  const trigger = screen.getByRole('button', { name: /Advanced Settings/ })
  await user.click(trigger)
  expect(trigger).toHaveAttribute('aria-expanded', 'true')
  return user
}

it('keeps all three scope switches padded and stacks them on narrow screens', async () => {
  await openAdvancedSettings()
  const switches = screen.getAllByRole('switch')
  expect(switches).toHaveLength(3)
  for (const control of switches) {
    expect(control).toBeVisible()
    // The switch hit target extends beyond its track on both axes.
    expect(control.closest('[data-settings-form-span]')).toHaveClass(
      'px-3',
      'py-2.5'
    )
  }
  expect(screen.getByRole('group', { name: 'Scope' })).toHaveClass(
    'grid-cols-1',
    'md:grid-cols-3'
  )
})

it('associates each scope label with its own keyboard-operable switch', async () => {
  const user = await openAdvancedSettings()
  const scope = within(screen.getByRole('group', { name: 'Scope' }))
  for (const name of ['Include Group', 'Include Model', 'Include Rule Name']) {
    const control = scope.getByRole('switch', { name })
    const initial = control.getAttribute('aria-checked')
    await user.click(scope.getByText(name))
    expect(control).toHaveAttribute('aria-checked', String(initial !== 'true'))
    expect(control).toHaveFocus()
    await user.keyboard('[Space]')
    expect(control).toHaveAttribute('aria-checked', initial)
  }
})
