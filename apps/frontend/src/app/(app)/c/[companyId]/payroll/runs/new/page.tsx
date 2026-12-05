import type { Metadata } from 'next'
import { texts } from '@/config'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { PayrollCreateForm } from '@/features/payroll/Forms'
import { payrollApi, payrollPage, payrollPerms } from '@/features/payroll/types'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.payroll.runs.newTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, payrollPerms.payrollManage)) return <NoPermission />
  const t = texts.payroll.runs
  const path = payrollPage(companyId, 'runs')
  return (
    <FormPage crumb={{ app: texts.apps.payroll.name, label: t.heading, href: path }} title={t.newTitle}>
      <PayrollCreateForm apiPath={payrollApi.runs(companyId)} docsPath={path} listHref={path} />
    </FormPage>
  )
}
