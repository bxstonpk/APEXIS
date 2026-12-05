import type { Metadata } from 'next'
import { Badge } from '@/components'
import { texts } from '@/config'
import { FormPage, loadItem } from '@/features/organization/pages'
import { LeaveForm } from '@/features/payroll/Forms'
import { LEAVE_QUERY_KEYS, payrollApi, payrollPage, payrollPerms, type Leave, type LeaveType } from '@/features/payroll/types'
import { PcActions, type PcAction } from '@/features/petty-cash/Actions'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.payroll.leaves.pageTitle }

type Props = { params: Promise<{ companyId: string; leaveId: string }>; searchParams: Promise<SearchParams> }

/** การลา — แก้ / ยกเลิกได้จนกว่างวดเงินเดือนที่ครอบช่วงลาจะอนุมัติ */
export default async function Page({ params, searchParams }: Props) {
  const { companyId, leaveId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.payroll.leaves
  const listHref = listHrefFromBack(payrollPage(companyId, 'leaves'), param(await searchParams, 'back'), LEAVE_QUERY_KEYS)
  const [res, types] = await Promise.all([
    loadItem<Leave>(payrollApi.leaves(companyId), leaveId, t.notFound),
    backendGet<LeaveType[]>(payrollApi.leaveTypes(companyId)).then((r) => r.data, () => [] as LeaveType[]),
  ])
  if ('panel' in res) return res.panel
  const x = res.item
  const canManage = can(ctx.permissions, payrollPerms.attendanceManage)
  const actions: PcAction[] =
    canManage && x.status === 'active' && !x.locked ? [{ path: 'cancel', label: t.cancel, confirm: t.cancelConfirm, danger: true }] : []
  return (
    <FormPage
      crumb={{ app: texts.apps.payroll.name, label: t.heading, href: listHref }}
      title={t.editTitle}
      description={`${x.employee.code} ${x.employee.name}`}
      aside={
        <Badge tone={x.status === 'cancelled' ? 'warning' : x.locked ? 'info' : 'success'} dot>
          {x.status === 'cancelled' ? texts.payroll.leaveStatuses.cancelled : x.locked ? t.locked : texts.payroll.leaveStatuses.active}
        </Badge>
      }
    >
      <div className="flex flex-col gap-6">
        <PcActions apiPath={`${payrollApi.leaves(companyId)}/${x.id}`} docNo="" actions={actions} />
        <LeaveForm apiPath={payrollApi.leaves(companyId)} listHref={listHref} employeesApi={payrollApi.employees(companyId)} types={types} canManage={canManage} item={x} />
      </div>
    </FormPage>
  )
}
