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
import { describe, expect, test } from 'vitest'

import {
  convertDetectedLanguage,
  INTERFACE_LANGUAGE_OPTIONS,
  normalizeInterfaceLanguage,
  toIntlLocale,
} from './languages'

describe('console languages', () => {
  test('offers only simplified Chinese and English', () => {
    expect(INTERFACE_LANGUAGE_OPTIONS.map((l) => l.code)).toEqual([
      'zhCN',
      'en',
    ])
  })
  test.each([
    'zh',
    'zh-CN',
    'zhTW',
    'zhCN',
    'zh_HK',
    'zh-Hant-TW',
    'zh-MO',
    'zh-Hans',
  ])('maps %s to the maintained Chinese resource', (code) => {
    expect(convertDetectedLanguage(code)).toBe('zhCN')
    expect(normalizeInterfaceLanguage(code)).toBe('zhCN')
  })
  test.each(['en', 'en-GB', 'fr', 'ru', 'ja', 'vi', 'invalid!', 'zhnotvalid'])(
    'uses English for %s',
    (code) => {
      expect(convertDetectedLanguage(code)).toBe('en')
      expect(normalizeInterfaceLanguage(code)).toBe('en')
    }
  )
  test.each([
    ['zhCN', 'zh-CN'],
    ['zhTW', 'zh-TW'],
    ['en', 'en'],
    ['fr', 'fr'],
    ['ru', 'ru'],
    ['vi', 'vi'],
    ['ja', 'ja'],
    ['invalid!', undefined],
  ])('preserves Intl compatibility for %s', (code, expected) => {
    expect(toIntlLocale(code)).toBe(expected)
  })
})
