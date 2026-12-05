import type { Metadata } from 'next'
import { texts } from '@/config'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { EmployeeForm } from '@/features/payroll/Forms'
import { payrollApi, payrollPage, payrollPerms } from '@/features/payroll/types'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.payroll.employees.newTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, payrollPerms.employeeManage)) return <NoPermission />
  const t = texts.payroll.employees
  const path = payrollPage(companyId, 'employees')
  return (
    <FormPage crumb={{ app: texts.apps.payroll.name, label: t.heading, href: path }} title={t.newTitle}>
      <EmployeeForm apiPath={payrollApi.employees(companyId)} listHref={path} departmentsApi={payrollApi.departments(companyId)} canManage />
    </FormPage>
  )
}
