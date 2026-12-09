import { backendGet } from '@/lib/server/backend'
import { faApi, type Category } from './types'

/** หมวดทรัพย์สินสำหรับฟอร์มทรัพย์สิน — สร้าง: เฉพาะหมวดที่ใช้งาน; แก้ไข: ทุกหมวด (หมวดเดิมอาจปิดใช้งานแล้ว) */
export async function loadCategories(companyId: string, activeOnly: boolean): Promise<Category[]> {
  const query = new URLSearchParams({ page_size: '100', sort: 'code' })
  if (activeOnly) query.set('status', 'active')
  return (await backendGet<Category[]>(faApi.categories(companyId), query)).data
}
