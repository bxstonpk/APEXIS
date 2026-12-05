import type { Metadata } from 'next'
import { texts } from '@/config'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { LeaveForm } from '@/features/payroll/Forms'
import { payrollApi, payrollPage, payrollPerms, type LeaveType } from '@/features/payroll/types'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.payroll.leaves.newTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, payrollPerms.attendanceManage)) return <NoPermission />
  const t = texts.payroll.leaves
  const path = payrollPage(companyId, 'leaves')
  const types = await backendGet<LeaveType[]>(payrollApi.leaveTypes(companyId)).then((r) => r.data, () => [] as LeaveType[])
  return (
    <FormPage crumb={{ app: texts.apps.payroll.name, label: t.heading, href: path }} title={t.newTitle}>
      <LeaveForm apiPath={payrollApi.leaves(companyId)} listHref={path} employeesApi={payrollApi.employees(companyId)} types={types} canManage />
    </FormPage>
  )
}
