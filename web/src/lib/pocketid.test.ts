import { expect, it } from 'vitest'
import { pocketIdResult } from './pocketid'

it('zeigt nur bekannte Texte', () => {
  expect(pocketIdResult('#pocketid=verknuepft')?.ok).toBe(true)
  expect(pocketIdResult('#pocketid=vergeben')?.text).toContain('anderen Benutzer')
  expect(pocketIdResult('#pocketid=constructor')?.text).toContain('nicht richtig geantwortet')
  expect(pocketIdResult('#pocketid=<b>')).toBeNull()
  expect(pocketIdResult('')).toBeNull()
})
