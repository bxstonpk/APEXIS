import { NextResponse, type NextRequest } from 'next/server'
import { appConfig } from '@/config'
import { SESSION_COOKIE, decodeSession, encodeSession, sessionCookieOptions } from '@/lib/server/session'

/**
 * GET /api/session/password-required — backend ตอบ 403 password_change_required ระหว่าง render ฝั่ง server
 * (ผู้ดูแลรีเซ็ตรหัสผ่านหลังผู้ใช้เข้าสู่ระบบแล้ว — cookie ยังไม่รู้) ตั้งสถานะใน cookie แล้วไปหน้าเปลี่ยนรหัสผ่าน
 * ไม่มี session = ไปหน้า login
 */
export function GET(request: NextRequest) {
  const session = decodeSession(request.cookies.get(SESSION_COOKIE)?.value)
  const url = request.nextUrl.clone()
  url.search = ''
  url.pathname = session ? appConfig.routes.changePassword : appConfig.routes.login
  const res = NextResponse.redirect(url)
  if (session) {
    const next = { ...session, user: { ...session.user, must_change_password: true } }
    res.cookies.set(SESSION_COOKIE, encodeSession(next), sessionCookieOptions(session.expiresAt))
  }
  return res
}
