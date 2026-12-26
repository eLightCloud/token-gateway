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
  test('the gateway address wraps next to its copy button on small screens', () => {
    const css = readFileSync(resolve('src/styles/lighting/gateway.css'), 'utf8')
    assert.match(
      css,
      /\.base-url\s*\{[^}]*grid-template-columns:\s*minmax\(0, 1fr\) auto/
    )
    assert.match(css, /\.base-url b\s*\{[^}]*grid-column:\s*1 \/ -1/)
  })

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

  test('loads focused announcement polish with readable type and touch-friendly controls', () => {
    assert.match(
      localStyles,
      /@import ['"]\.\/lighting\/announcements\.css['"];/
    )
    assert.ok(
      localStyles.indexOf('announcements.css') >
        localStyles.indexOf('portal-redesign.css')
    )

    const announcementStyles = readFileSync(
      resolve('src/styles/lighting/announcements.css'),
      'utf8'
    )
    assert.match(
      announcementStyles,
      /\.announcement-detail-body\s*\{[^}]*line-height:\s*1\.9/s
    )
    assert.match(
      announcementStyles,
      /\.portal-notifications \[data-slot='tabs-trigger'\]\s*\{[^}]*min-height:\s*44px/s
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

test('narrow screens keep the account controls and sign-in fields without the desktop illustration', () => {
  const css = readFileSync(resolve('src/styles/lighting/visitor.css'), 'utf8')
  assert.match(localStyles, /lighting\/visitor\.css/)
  assert.match(
    css,
    /@media \(max-width: 850px\)[\s\S]*?\.login-showcase\s*\{\s*display: none/
  )
  assert.match(
    css,
    /@media \(max-width: 767px\)[\s\S]*?div\.bulletin-feed\s*\{\s*width: 100%/
  )
  assert.match(css, /\.bulletin-feed[^{]*\{[^}]*max-height: min\(78dvh/)
})
