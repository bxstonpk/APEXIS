import type { Metadata } from 'next'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { AdjustmentsEditor } from '@/features/hr/Forms'
import { hrApi, hrPage, hrPerms, PAY_RUN_QUERY_KEYS, type AdjustmentType, type PayRun } from '@/features/hr/types'
import { PayRunStatus, SlipsTable } from '@/features/hr/Views'
import { FormPage, loadItem } from '@/features/organization/pages'
import { PcActions, type PcAction } from '@/features/petty-cash/Actions'
import { Facts } from '@/features/sales/Views'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.payRuns.pageTitle }

type Props = { params: Promise<{ companyId: string; runId: string }>; searchParams: Promise<SearchParams> }

/**
 * ใบสรุปค่าแรง — ร่าง: ใบรายคนคำนวณสด + แก้เงินบวก / หัก + อนุมัติ; อนุมัติแล้ว: ยอดที่แช่ + ยอดจ่ายจากการเงิน
 * ประเภทเงินบวก / หักโหลดพร้อมกับใบ (เฉพาะร่างที่แก้ได้)
 */
export default async function Page({ params, searchParams }: Props) {
  const { companyId, runId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.payRuns
  const f = t.fields
  const listHref = listHrefFromBack(hrPage(companyId, 'pay-runs'), param(await searchParams, 'back'), PAY_RUN_QUERY_KEYS)
  const canManage = can(ctx.permissions, hrPerms.payRunManage)
  const canApprove = can(ctx.permissions, hrPerms.payRunApprove)
  const [res, types] = await Promise.all([
    loadItem<PayRun>(hrApi.payRuns(companyId), runId, t.notFound),
    canManage
      ? backendGet<AdjustmentType[]>(hrApi.adjustmentTypes(companyId), new URLSearchParams({ status: 'active', page_size: '100' })).then(
          (r) => r.data,
          () => [] as AdjustmentType[],
        )
      : Promise.resolve([] as AdjustmentType[]),
  ])
  if ('panel' in res) return res.panel
  const x = res.item
  const draft = x.status === 'draft'
  const paid = x.status === 'approved' && x.paid !== '0'
  const actions: PcAction[] = []
  if ((draft && canManage) || (x.status === 'approved' && canApprove && !paid)) {
    actions.push({ path: 'cancel', label: t.actions.cancel, confirm: t.actions.cancelConfirm, danger: true })
  }
  if (draft && canApprove) actions.push({ path: 'approve', label: t.actions.approve, confirm: t.actions.approveConfirm, primary: true })
  const money = (v: string) => <span className="tabular-nums">{formatAmount(v)}</span>
  return (
    <FormPage
      crumb={{ app: texts.apps.hr.name, label: t.heading, href: listHref }}
      title={format(t.title, { no: x.document_no })}
      description={format(t.periodLabel, { start: formatDate(x.period_start), end: formatDate(x.period_end) })}
      aside={<PayRunStatus status={x.status} />}
    >
      <div className="flex flex-col gap-6">
        <PcActions
          apiPath={`${hrApi.payRuns(companyId)}/${x.id}`}
          docNo={x.document_no}
          actions={actions}
          printHref={x.status === 'cancelled' ? undefined : `${hrPage(companyId, 'pay-runs')}/${x.id}/print`}
          prints={x.status === 'approved' ? [{ href: `${hrPage(companyId, 'pay-runs')}/${x.id}/slips`, label: t.actions.printSlips }] : []}
        />
        <Facts
          items={[
            [f.description, x.description],
            [f.contractors, <span key="c" className="tabular-nums">{x.slips.length}</span>],
            [f.net, <span key="n" className="font-semibold tabular-nums">{formatAmount(x.totals.net)}</span>],
            ...(x.status === 'approved'
              ? ([
                  [f.paid, money(x.paid)],
                  [f.outstanding, money(x.outstanding)],
                  [f.entry, x.entry?.code ?? ''],
                ] as [string, React.ReactNode][])
              : []),
            [f.createdBy, x.created_by.name],
            ...(x.approved_by ? ([[f.approvedBy, `${x.approved_by.name} · ${formatDate(x.approved_at?.slice(0, 10))}`]] as [string, React.ReactNode][]) : []),
          ]}
        />
        <SlipsTable slips={x.slips} totals={x.totals} showPaid={x.status === 'approved'} />
        {draft && canManage && (
          <AdjustmentsEditor
            apiPath={`${hrApi.payRuns(companyId)}/${x.id}`}
            description={x.description}
            slips={x.slips}
            types={types}
            initial={x.slips.flatMap((s) => s.adjustments.map((a) => ({ contractor: s.contractor.id, type: a.type.id, amount: a.amount, note: a.note })))}
          />
        )}
      </div>
    </FormPage>
  )
}
