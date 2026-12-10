// @vitest-environment node
import { NextRequest } from 'next/server'
import { describe, expect, it } from 'vitest'
import { appConfig } from '@/config'
import { SESSION_COOKIE, decodeSession, encodeSession } from '@/lib/server/session'
import { GET } from './route'

const ORIGIN = 'http://localhost:5173'
const cookie = encodeSession({
  token: 'tok',
  expiresAt: '2099-01-01T00:00:00Z',
  user: { id: 'u', email: 'a@b.co', name: 'A', status: 'active', must_change_password: false },
})

describe('GET /api/session/password-required', () => {
  it('ตั้งสถานะต้องเปลี่ยนรหัสผ่านใน cookie แล้วไปหน้าเปลี่ยนรหัสผ่าน', () => {
    const res = GET(new NextRequest(`${ORIGIN}/api/session/password-required`, { headers: { cookie: `${SESSION_COOKIE}=${cookie}` } }))
    expect(new URL(res.headers.get('location')!).pathname).toBe(appConfig.routes.changePassword)
    const next = decodeSession(res.cookies.get(SESSION_COOKIE)!.value)
    expect(next?.user.must_change_password).toBe(true)
    expect(next?.token).toBe('tok')
  })

  it('ไม่มี session -> หน้า login', () => {
    const res = GET(new NextRequest(`${ORIGIN}/api/session/password-required`))
    expect(new URL(res.headers.get('location')!).pathname).toBe(appConfig.routes.login)
    expect(res.cookies.get(SESSION_COOKIE)).toBeUndefined()
  })
})
