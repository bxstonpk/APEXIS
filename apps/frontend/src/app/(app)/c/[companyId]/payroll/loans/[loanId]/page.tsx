import type { Metadata } from 'next'
import Link from 'next/link'
import { Badge } from '@/components'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { FormPage, loadItem } from '@/features/organization/pages'
import { LOAN_QUERY_KEYS, payrollApi, payrollPage, payrollPerms, type Loan } from '@/features/payroll/types'
import { PcActions, type PcAction } from '@/features/petty-cash/Actions'
import { Facts } from '@/features/sales/Views'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.payroll.loans.pageTitle }

type Props = { params: Promise<{ companyId: string; loanId: string }>; searchParams: Promise<SearchParams> }

/** เงินกู้ — ยอด / หักแล้ว / คงค้าง + งวดเงินเดือนที่หัก; ยกเลิกได้เมื่อยังไม่ถูกหัก */
export default async function Page({ params, searchParams }: Props) {
  const { companyId, loanId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.payroll.loans
  const f = t.fields
  const listHref = listHrefFromBack(payrollPage(companyId, 'loans'), param(await searchParams, 'back'), LOAN_QUERY_KEYS)
  const res = await loadItem<Loan>(payrollApi.loans(companyId), loanId, t.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  const actions: PcAction[] =
    x.status === 'active' && x.deducted === '0' && can(ctx.permissions, payrollPerms.payrollManage)
      ? [{ path: 'cancel', label: t.cancel, confirm: t.cancelConfirm, danger: true }]
      : []
  const money = (v: string) => <span className="tabular-nums">{formatAmount(v)}</span>
  const runsPath = payrollPage(companyId, 'runs')
  return (
    <FormPage
      crumb={{ app: texts.apps.payroll.name, label: t.heading, href: listHref }}
      title={format(t.title, { no: x.document_no })}
      description={`${x.employee.code} ${x.employee.name}`}
      aside={
        <Badge tone={x.status === 'cancelled' ? 'warning' : x.outstanding === '0' ? 'success' : 'info'} dot>
          {x.status === 'active' && x.outstanding === '0' ? f.paidOff : texts.payroll.loanStatuses[x.status]}
        </Badge>
      }
    >
      <div className="flex flex-col gap-6">
        <PcActions apiPath={`${payrollApi.loans(companyId)}/${x.id}`} docNo={x.document_no} actions={actions} />
        <Facts
          items={[
            [f.date, formatDate(x.date)],
            [f.amount, <span key="a" className="font-semibold tabular-nums">{formatAmount(x.amount)}</span>],
            [f.installment, money(x.installment)],
            [f.voucher, <span key="v" className="font-mono text-[13px]">{x.voucher.document_no}</span>],
            [f.deducted, money(x.deducted)],
            [f.outstanding, money(x.outstanding)],
            [f.note, x.note],
          ]}
        />
        <section aria-labelledby="deductions" className="flex flex-col gap-3">
          <h2 id="deductions" className="text-[15px] font-semibold">{t.sections.deductions}</h2>
          <div className="rounded-(--radius-panel) border border-line bg-surface shadow-card">
            {x.deductions.length === 0 ? (
              <p className="px-4 py-6 text-center text-sm text-ink-muted">{t.noDeductions}</p>
            ) : (
              <table className="w-full border-collapse text-sm">
                <tbody>
                  {x.deductions.map((d) => (
                    <tr key={d.pay_run.id} className="border-b border-line last:border-b-0">
                      <td className="px-4 py-2">
                        <Link href={`${runsPath}/${d.pay_run.id}`} className="font-mono text-[13px] text-primary hover:underline">
                          {d.pay_run.document_no}
                        </Link>
                      </td>
                      <td className="px-4 py-2 text-right tabular-nums">{formatAmount(d.amount)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </section>
      </div>
    </FormPage>
  )
}
