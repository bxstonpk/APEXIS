import type { ReactNode } from 'react'
import { AppShell } from '@/features/shell'
import { appMetadata } from '@/features/shell/appRoutes'

export const metadata = appMetadata('assets')

/** แอปทรัพย์สิน — ทุกประเภทธุรกิจ */
export default async function AssetsLayout({ params, children }: { params: Promise<{ companyId: string }>; children: ReactNode }) {
  const { companyId } = await params
  return (
    <AppShell companyId={companyId} appKey="assets">
      {children}
    </AppShell>
  )
}
