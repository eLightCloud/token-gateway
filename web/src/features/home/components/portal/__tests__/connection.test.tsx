import { render, screen, fireEvent } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'

import {
  connectionLink,
  initialConnection,
  isConnectionLink,
} from '../initial-connection'
import { Samples } from '../samples'

afterEach(() => window.history.replaceState(null, '', '/'))

test('a model and tool survive a trip through API Keys with a local return URL', () => {
  const target = connectionLink('team/my-model', 2, 1)
  expect(isConnectionLink(target)).toBe(true)
  window.history.replaceState(null, '', target)
  expect(initialConnection()).toEqual({
    model: 'team/my-model',
    protocol: 2,
    tool: 1,
  })
  expect(isConnectionLink('https://example.com/#test')).toBe(false)
  expect(isConnectionLink(target.replace('#test', '&key=secret#test'))).toBe(
    false
  )
  expect(connectionLink('sk-private', 2, 1)).not.toContain('sk-private')
})

test('a catalog link selects the matching guide and never runs a request', () => {
  window.history.replaceState(null, '', '/?model=test&protocol=Gemini#test')
  expect(initialConnection()).toEqual({ model: 'test', protocol: 3, tool: 7 })
  render(
    <Samples host='https://example.com' model='test' protocol={3} tool={7} />
  )
  expect(screen.getByText(/curl .*\/v1\/models/)).toBeInTheDocument()
  expect(
    screen.getByText(/curl .*\/v1beta\/models\/test:generateContent/)
  ).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'Python 3' }))
  expect(screen.getByText(/read -rs LIGHTING_API_KEY/)).toBeVisible()
  expect(screen.getByText(/Read-Host "Gateway Key"/)).toBeVisible()
  expect(screen.getByText('python3 lighting-test.py')).toBeInTheDocument()
  expect(
    screen.getByText('python3 lighting-test.py --generate')
  ).toBeInTheDocument()
  expect(screen.getByText(/urllib.error.HTTPError/)).toHaveTextContent(
    'X-Lighting-Request-Id'
  )
  fireEvent.click(screen.getByRole('button', { name: 'Node.js 18+' }))
  expect(screen.getByText('node lighting-test.mjs')).toBeInTheDocument()
  expect(
    screen.getByText('node lighting-test.mjs --generate')
  ).toBeInTheDocument()
  expect(screen.getByText(/const key = process.env/)).toHaveTextContent(
    'x-goog-api-key'
  )
})
