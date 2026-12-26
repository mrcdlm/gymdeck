import { expect, it } from 'vitest'
import { deviceName, formatBytes } from './device'

it.each([
  ['Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile/15E148 Safari/604.1', 'iPhone · Safari'],
  ['Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148', 'iPhone · App'],
  ['Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36 Edg/140.0', 'Windows · Edge'],
  ['Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0', 'Linux · Firefox'],
  ['', 'Unbekanntes Gerät'],
])('erkennt %s', (userAgent, name) => {
  expect(deviceName(userAgent)).toBe(name)
})

it('schreibt Größen deutsch', () => {
  expect(formatBytes(5.76 * 1024 * 1024)).toBe('5,8 MB')
  expect(formatBytes(1234 * 1024 * 1024)).toBe('1.234 MB')
})
