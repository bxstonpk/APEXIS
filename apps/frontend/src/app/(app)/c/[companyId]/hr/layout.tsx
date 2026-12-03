import type { ReactNode } from 'react'
import { AppShell } from '@/features/shell'
import { appMetadata } from '@/features/shell/appRoutes'

export const metadata = appMetadata('hr')

/** แอปบุคคล (ผู้รับเหมา / ลงงาน / ใบสรุปค่าแรง) — ทุกประเภทธุรกิจ */
export default async function HrLayout({ params, children }: { params: Promise<{ companyId: string }>; children: ReactNode }) {
  const { companyId } = await params
  return (
    <AppShell companyId={companyId} appKey="hr">
      {children}
    </AppShell>
  )
}
