import type { Metadata } from 'next'
import { texts } from '@/config'
import { StockOpeningImport } from '@/features/inventory/OpeningImport'
import { invApi, inventoryPage, invPerms } from '@/features/inventory/types'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.inventory.documents.openingImport.title }

/** นำเข้าสินค้ายกมา (CSV) — ต้องมีสิทธิ์สร้าง + ผ่านเอกสารสต็อก */
export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, invPerms.documentManage) || !can(ctx.permissions, invPerms.documentPost)) return <NoPermission />
  const t = texts.inventory.documents
  const path = inventoryPage(companyId, 'documents')
  return (
    <FormPage crumb={{ app: texts.apps.inventory.name, label: t.heading, href: path }} title={t.openingImport.title}>
      <StockOpeningImport importPath={`${invApi.documents(companyId)}/opening-imports`} listHref={`${path}?type=opening`} />
    </FormPage>
  )
}
