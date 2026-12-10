/**
 * ค่าตั้งของแอปที่ไม่ใช่ข้อความ: ที่อยู่ API, path ของหน้า, ชื่อ cookie
 * ข้อความที่แสดงบนหน้าจออยู่ที่ texts.ts / locales/
 */
import { brand } from './brand'

export const appConfig = {
  api: {
    /** browser เรียก API ผ่าน Next (origin เดียวกัน) — Next เติม token จาก HttpOnly cookie แล้วส่งต่อไป backend */
    baseUrl: '/api/v1',
    /** route handler ของ Next สำหรับเข้า / ออกจากระบบ (ตั้ง / ลบ cookie) */
    session: '/api/session',
    /** เปลี่ยนรหัสผ่านของตัวเอง (ผ่าน Next — อัปเดต session ใน cookie ด้วย) */
    sessionPassword: '/api/session/password',
    /** path บน backend (Go) — ใช้ฝั่ง server ของ Next เท่านั้น */
    backend: {
      login: '/api/v1/auth/tokens',
      password: '/api/v1/me/password',
    },
  },

  /** path ของหน้า — ใช้ทั้งใน router และลิงก์ / redirect */
  routes: {
    home: '/',
    login: '/login',
    /** บังคับเปลี่ยนรหัสผ่าน (บัญชีที่ผู้ดูแลสร้างให้) */
    changePassword: '/change-password',
    /** route handler ที่ลบ cookie แล้วพาไปหน้า login (ใช้เมื่อ backend ตอบ 401 ระหว่าง render ฝั่ง server) */
    sessionExpired: '/api/session/expired',
    /** route handler ที่ตั้งสถานะ "ต้องเปลี่ยนรหัสผ่าน" ใน cookie (backend ตอบ 403 password_change_required — ผู้ดูแลรีเซ็ตรหัสผ่าน) */
    passwordRequired: '/api/session/password-required',
    companies: '/companies',
    newCompany: '/companies/new',
  },

  /** ชื่อ query parameter ที่ใช้พากลับไปหน้าเดิมหลังเข้าสู่ระบบ เช่น /login?redirect=/ledger/reports */
  redirectParam: 'redirect',

  /** cookie เก็บ session (HttpOnly — JavaScript ฝั่ง browser อ่านไม่ได้) */
  cookies: {
    session: `${brand.key}_session`,
    /** บริษัทที่เปิดล่าสุด — เปิดเว็บครั้งถัดไปเข้าบริษัทนี้ทันที */
    company: `${brand.key}_company`,
  },

  /** ขนาดหน้าเริ่มต้นของหน้ารายการ (backend: ค่าเริ่มต้น 20 สูงสุด 100) */
  pageSize: 20,
} as const
