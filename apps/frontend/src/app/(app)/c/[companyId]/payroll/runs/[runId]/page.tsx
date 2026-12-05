import type { Metadata } from 'next'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { FormPage, loadItem } from '@/features/organization/pages'
import { BankFileButton } from '@/features/payroll/BankFile'
import { PayrollLinesEditor } from '@/features/payroll/Forms'
import { payrollApi, payrollPage, payrollPerms, RUN_QUERY_KEYS, type IncomeType, type PayrollRun } from '@/features/payroll/types'
import { PayrollSlipsTable, RunStatus } from '@/features/payroll/Views'
import { PcActions, type PcAction } from '@/features/petty-cash/Actions'
import { Facts } from '@/features/sales/Views'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.payroll.runs.pageTitle }

type Props = { params: Promise<{ companyId: string; runId: string }>; searchParams: Promise<SearchParams> }

/**
 * งวดเงินเดือน — ร่าง: ใบรายคนคำนวณสด + แก้เงินได้ / เงินหัก + อนุมัติ; อนุมัติแล้ว: ยอดที่แช่ + ใบจ่ายของการเงิน + สลิป / ไฟล์โอน
 * ประเภทเงินได้ / เงินหักโหลดพร้อมกับงวด (เฉพาะร่างที่แก้ได้)
 */
export default async function Page({ params, searchParams }: Props) {
  const { companyId, runId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.payroll.runs
  const f = t.fields
  const path = payrollPage(companyId, 'runs')
  const listHref = listHrefFromBack(path, param(await searchParams, 'back'), RUN_QUERY_KEYS)
  const canManage = can(ctx.permissions, payrollPerms.payrollManage)
  const canApprove = can(ctx.permissions, payrollPerms.payrollApprove)
  const [res, types] = await Promise.all([
    loadItem<PayrollRun>(payrollApi.runs(companyId), runId, t.notFound),
    canManage ? backendGet<IncomeType[]>(payrollApi.incomeTypes(companyId)).then((r) => r.data, () => [] as IncomeType[]) : Promise.resolve([] as IncomeType[]),
  ])
  if ('panel' in res) return res.panel
  const x = res.item
  const draft = x.status === 'draft'
  const approved = x.status === 'approved'
  const actions: PcAction[] = []
  if ((draft && canManage) || (approved && canApprove && !x.payment)) {
    actions.push({ path: 'cancel', label: t.actions.cancel, confirm: t.actions.cancelConfirm, danger: true })
  }
  if (draft && canApprove) actions.push({ path: 'approve', label: t.actions.approve, confirm: t.actions.approveConfirm, primary: true })
  return (
    <FormPage
      crumb={{ app: texts.apps.payroll.name, label: t.heading, href: listHref }}
      title={format(t.title, { no: x.document_no })}
      description={`${format(t.periodLabel, { start: formatDate(x.period_start), end: formatDate(x.period_end) })} · ${texts.payroll.schedules[x.schedule]} · ${texts.payroll.parts[x.part]}`}
      aside={<RunStatus status={x.status} />}
    >
      <div className="flex flex-col gap-6">
        <PcActions apiPath={`${payrollApi.runs(companyId)}/${x.id}`} docNo={x.document_no} actions={actions}
          printHref={approved ? `${path}/${x.id}/payslips` : undefined} />
        <Facts
          items={[
            [f.description, x.description],
            [f.employees, <span key="e" className="tabular-nums">{x.slips.length}</span>],
            [f.gross, <span key="g" className="tabular-nums">{formatAmount(x.totals.gross)}</span>],
            [f.net, <span key="n" className="font-semibold tabular-nums">{formatAmount(x.totals.net)}</span>],
            ...(approved
              ? ([
                  [f.entry, x.entry?.document_no ?? ''],
                  [f.payment, x.payment ? `${x.payment.document_no} · ${formatDate(x.payment.date)}` : f.unpaid],
                ] as [string, React.ReactNode][])
              : []),
            [f.createdBy, x.created_by.name],
            ...(x.approved_by ? ([[f.approvedBy, `${x.approved_by.name} · ${formatDate(x.approved_at?.slice(0, 10))}`]] as [string, React.ReactNode][]) : []),
          ]}
        />
        {approved && (
          <div className="flex justify-end print:hidden">
            <BankFileButton slips={x.slips} filename={`${x.document_no}_bank.csv`} />
          </div>
        )}
        <PayrollSlipsTable slips={x.slips} totals={x.totals} />
        {draft && canManage && <PayrollLinesEditor apiPath={`${payrollApi.runs(companyId)}/${x.id}`} run={x} types={types} />}
      </div>
    </FormPage>
  )
}
