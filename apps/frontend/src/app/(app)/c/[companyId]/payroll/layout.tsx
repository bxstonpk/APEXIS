import type { ReactNode } from 'react'
import { AppShell } from '@/features/shell'
import { appMetadata } from '@/features/shell/appRoutes'

export const metadata = appMetadata('payroll')

/** แอปเงินเดือน (พนักงานประจำ / ลงเวลา / ลา / งวดเงินเดือน / เงินกู้) — ทุกประเภทธุรกิจ */
export default async function PayrollLayout({ params, children }: { params: Promise<{ companyId: string }>; children: ReactNode }) {
  const { companyId } = await params
  return (
    <AppShell companyId={companyId} appKey="payroll">
      {children}
    </AppShell>
  )
}
