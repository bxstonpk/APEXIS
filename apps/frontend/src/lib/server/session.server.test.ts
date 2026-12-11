// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { cookieSecure, decodeSession, encodeSession, safeRedirect, sameOrigin, type Session } from './session'

const session: Session = {
  token: 'tok',
  expiresAt: '2099-01-01T00:00:00Z',
  user: { id: 'u1', email: 'owner@example.com', name: 'Owner', status: 'active' },
}

describe('session cookie', () => {
  it('encode แล้ว decode ได้ค่าเดิม', () => {
    expect(decodeSession(encodeSession(session))).toEqual(session)
  })

  it('หมดอายุ / ค่าเสีย / ไม่มี token = null', () => {
    expect(decodeSession(encodeSession({ ...session, expiresAt: '2000-01-01T00:00:00Z' }))).toBeNull()
    expect(decodeSession(encodeSession({ ...session, token: '' }))).toBeNull()
    expect(decodeSession('not-base64-json')).toBeNull()
    expect(decodeSession(undefined)).toBeNull()
  })
})

describe('safeRedirect', () => {
  it('รับเฉพาะ path ภายในแอป', () => {
    expect(safeRedirect('/sales?page=2')).toBe('/sales?page=2')
    for (const bad of [null, '', 'https://evil.com', '//evil.com', '/\\evil.com', 'sales']) {
      expect(safeRedirect(bad)).toBe('/')
    }
  })
})

describe('sameOrigin', () => {
  const url = 'http://localhost:5173/api/session'
  it('Origin ตรงกัน = ผ่าน, ต่างกัน = ไม่ผ่าน', () => {
    expect(sameOrigin(new Request(url, { headers: { origin: 'http://localhost:5173' } }))).toBe(true)
    expect(sameOrigin(new Request(url, { headers: { origin: 'https://evil.com' } }))).toBe(false)
  })
  it('server bind 0.0.0.0 (Docker / หลัง proxy): เทียบกับ Host / X-Forwarded-Host', () => {
    const bound = 'http://0.0.0.0:3000/api/session'
    const req = (headers: Record<string, string>) => new Request(bound, { headers })
    expect(sameOrigin(req({ origin: 'http://erp.local:13000', host: 'erp.local:13000' }))).toBe(true)
    expect(sameOrigin(req({ origin: 'https://erp.example.com', host: 'web:3000', 'x-forwarded-host': 'erp.example.com' }))).toBe(true)
    expect(sameOrigin(req({ origin: 'https://evil.com', host: 'erp.local:13000' }))).toBe(false)
    expect(sameOrigin(req({ origin: 'null', host: 'erp.local:13000' }))).toBe(false)
  })
  it('ไม่มี Origin ใช้ Sec-Fetch-Site', () => {
    expect(sameOrigin(new Request(url, { headers: { 'sec-fetch-site': 'same-origin' } }))).toBe(true)
    expect(sameOrigin(new Request(url, { headers: { 'sec-fetch-site': 'cross-site' } }))).toBe(false)
  })
})

describe('cookieSecure', () => {
  it('production = Secure เว้นแต่ปิดด้วย APEXIS_COOKIE_SECURE=false', () => {
    expect(cookieSecure({ NODE_ENV: 'production' })).toBe(true)
    expect(cookieSecure({ NODE_ENV: 'production', APEXIS_COOKIE_SECURE: 'false' })).toBe(false)
    expect(cookieSecure({ NODE_ENV: 'development' })).toBe(false)
    expect(cookieSecure({ NODE_ENV: 'development', APEXIS_COOKIE_SECURE: 'true' })).toBe(true)
  })
})
