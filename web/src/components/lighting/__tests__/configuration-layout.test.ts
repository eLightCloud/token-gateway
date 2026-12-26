import { readFileSync } from 'node:fs'

import { expect, test } from 'vitest'

const styles = readFileSync('src/styles/lighting/configuration.css', 'utf8')

test('desktop configuration editors gain space while keeping a viewport margin', () => {
  expect(styles).toContain('width: min(760px, 100vw - 40px)')
  expect(styles).toContain('height: min(820px, 100dvh - 40px)')
})

test('channel editing allows the connection and model columns to sit side by side on wide screens', () => {
  expect(styles).toContain('width: min(960px, 100vw - 40px)')
  expect(styles).not.toMatch(
    /\[role='tabpanel'\] > \.grid\s*\{[^}]*grid-template-columns:\s*minmax\(0, 1fr\);/
  )
})
