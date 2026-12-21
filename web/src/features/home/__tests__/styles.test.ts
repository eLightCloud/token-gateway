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
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { describe, test } from 'vitest'

const mainSource = readFileSync(resolve('src/main.tsx'), 'utf8')
const localStyles = readFileSync(resolve('src/styles/local.css'), 'utf8')
const homeStyles = readFileSync(resolve('src/styles/lighting-home.css'), 'utf8')
const portalStyles = readFileSync(
  resolve('src/styles/lighting/portal-redesign.css'),
  'utf8'
)

describe('Lighting homepage style entry', () => {
  test('loads local styles after the upstream global stylesheet', () => {
    const upstreamIndex = mainSource.indexOf("import './styles/index.css'")
    const localIndex = mainSource.indexOf("import './styles/local.css'")

    assert.ok(upstreamIndex >= 0)
    assert.ok(localIndex > upstreamIndex)
    assert.match(localStyles, /@import ['"]\.\/lighting-home\.css['"];/)
  })

  test('keeps the layout selectors required by the local homepage', () => {
    for (const selector of [
      '.home-skip-link',
      '.home-page',
      '.home-shell',
      '.home-hero',
      "[data-public-header-variant='reference']",
    ]) {
      assert.ok(homeStyles.includes(selector), `missing ${selector}`)
    }
  })

  test('loads the public redesign after existing local styles', () => {
    assert.match(
      localStyles,
      /@import ['"]\.\/lighting\/portal-redesign\.css['"];/
    )
    assert.ok(
      localStyles.indexOf('portal-redesign.css') >
        localStyles.indexOf('lighting/entry.css')
    )
  })

  test('keeps mobile layouts and reduced-motion fallbacks for all redesigned surfaces', () => {
    for (const selector of [
      '.portal-home .home-hero-layout',
      '.portal-auth .auth-layout',
      '.portal-notifications',
      '@media (max-width: 640px)',
      '@media (prefers-reduced-motion: reduce)',
    ]) {
      assert.ok(portalStyles.includes(selector), `missing ${selector}`)
    }
  })
})
