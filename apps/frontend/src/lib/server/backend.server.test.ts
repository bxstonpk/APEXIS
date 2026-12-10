// @vitest-environment node
import { afterEach, describe, expect, it, vi } from 'vitest'
import { appConfig } from '@/config'
import { ApiError } from '@/lib/http'
import { SESSION_COOKIE, encodeSession } from './session'

const cookie = encodeSession({
  token: 'tok',
  expiresAt: '2099-01-01T00:00:00Z',
  user: { id: 'u', email: 'a@b.co', name: 'A', status: 'active', must_change_password: false },
})
vi.mock('next/headers', () => ({ cookies: async () => ({ get: (name: string) => (name === SESSION_COOKIE ? { value: cookie } : undefined) }) }))
vi.mock('next/navigation', () => ({
  redirect: (to: string) => {
    throw new Error(`redirect:${to}`)
  },
}))

const { backendGet } = await import('./backend')
const reply = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json' } })

afterEach(() => vi.restoreAllMocks())

describe('backendGet', () => {
  it('สำเร็จ = data + meta พร้อม Bearer', async () => {
    const fetch = vi.spyOn(globalThis, 'fetch').mockResolvedValue(reply(200, { data: [1], meta: { page: 1, page_size: 20, total: 1 } }))
    expect(await backendGet('/x')).toEqual({ data: [1], meta: { page: 1, page_size: 20, total: 1 } })
    expect((fetch.mock.calls[0]![1]!.headers as Record<string, string>).Authorization).toBe('Bearer tok')
  })

  it('401 = session หมดอายุ', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(reply(401, { error: { code: 'unauthenticated' } }))
    await expect(backendGet('/x')).rejects.toThrow(`redirect:${appConfig.routes.sessionExpired}`)
  })

  it('403 password_change_required (ถูกรีเซ็ตรหัสผ่าน) = ไปตั้งรหัสผ่านใหม่; 403 อื่น = ApiError', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(reply(403, { error: { code: 'password_change_required' } }))
    await expect(backendGet('/x')).rejects.toThrow(`redirect:${appConfig.routes.passwordRequired}`)
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(reply(403, { error: { code: 'permission_denied', message: 'x' } }))
    await expect(backendGet('/x')).rejects.toBeInstanceOf(ApiError)
  })
})
