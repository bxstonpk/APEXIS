import type { Metadata } from 'next'
import { Alert } from '@/components'
import { format, texts } from '@/config'
import { FormPage, loadItem } from '@/features/organization/pages'
import { AllowanceForm, EmployeeForm, SalariesEditor } from '@/features/payroll/Forms'
import { EMPLOYEE_QUERY_KEYS, payrollApi, payrollPage, payrollPerms, type Allowance, type Employee, type Salary } from '@/features/payroll/types'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.payroll.employees.pageTitle }

type Props = { params: Promise<{ companyId: string; employeeId: string }>; searchParams: Promise<SearchParams> }

/** พนักงาน + ประวัติเงินเดือน + ค่าลดหย่อนปีนี้ (โหลดพร้อมกัน) */
export default async function Page({ params, searchParams }: Props) {
  const { companyId, employeeId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.payroll.employees
  const listHref = listHrefFromBack(payrollPage(companyId, 'employees'), param(await searchParams, 'back'), EMPLOYEE_QUERY_KEYS)
  const year = new Date().getFullYear()
  const fail = (err: unknown) => ({ error: errorMessage(err) })
  const [res, salaries, allowance] = await Promise.all([
    loadItem<Employee>(payrollApi.employees(companyId), employeeId, t.notFound),
    backendGet<Salary[]>(payrollApi.salaries(companyId, employeeId)).then((r) => r.data, fail),
    backendGet<Allowance>(payrollApi.allowances(companyId, employeeId, year)).then((r) => r.data, fail),
  ])
  if ('panel' in res) return res.panel
  const x = res.item
  const canManage = can(ctx.permissions, payrollPerms.employeeManage)
  return (
    <FormPage crumb={{ app: texts.apps.payroll.name, label: t.heading, href: listHref }} title={format(t.editTitle, { code: x.code })} description={x.name}>
      <div className="flex flex-col gap-8">
        <EmployeeForm apiPath={payrollApi.employees(companyId)} listHref={listHref} departmentsApi={payrollApi.departments(companyId)} canManage={canManage} item={x} />
        {'error' in salaries ? (
          <Alert tone="error">{salaries.error}</Alert>
        ) : (
          <SalariesEditor apiPath={payrollApi.salaries(companyId, x.id)} canManage={canManage} initial={salaries} />
        )}
        {'error' in allowance ? (
          <Alert tone="error">{allowance.error}</Alert>
        ) : (
          <AllowanceForm apiBase={`${payrollApi.employees(companyId)}/${x.id}/allowances`} canManage={canManage} initial={allowance} />
        )}
      </div>
    </FormPage>
  )
}
