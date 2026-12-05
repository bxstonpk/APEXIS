import type { Metadata } from 'next'
import { texts } from '@/config'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { LoanForm } from '@/features/payroll/Forms'
import { payrollApi, payrollPage, payrollPerms } from '@/features/payroll/types'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.payroll.loans.newTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, payrollPerms.payrollManage)) return <NoPermission />
  const t = texts.payroll.loans
  const path = payrollPage(companyId, 'loans')
  return (
    <FormPage crumb={{ app: texts.apps.payroll.name, label: t.heading, href: path }} title={t.newTitle}>
      <LoanForm apiPath={payrollApi.loans(companyId)} listHref={path} employeesApi={payrollApi.employees(companyId)} fundsApi={payrollApi.funds(companyId)} />
    </FormPage>
  )
}
