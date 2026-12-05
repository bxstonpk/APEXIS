import { Printer } from 'lucide-react'
import type { Metadata } from 'next'
import { Alert, ButtonLink } from '@/components'
import { format, texts } from '@/config'
import { PrintButton } from '@/features/payroll/PrintButton'
import { loadItem } from '@/features/organization/pages'
import { payrollApi, payrollPage, type PayrollRun } from '@/features/payroll/types'
import { Payslip } from '@/features/payroll/Views'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.payroll.payslip.pageTitle }

type Props = { params: Promise<{ companyId: string; runId: string }> }

/** สลิปเงินเดือนของทั้งงวด — 1 คนต่อหน้าพิมพ์ (เฉพาะงวดที่อนุมัติแล้ว) */
export default async function Page({ params }: Props) {
  const { companyId, runId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.payroll.payslip
  const res = await loadItem<PayrollRun>(payrollApi.runs(companyId), runId, texts.payroll.runs.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  const back = `${payrollPage(companyId, 'runs')}/${x.id}`
  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-2 print:hidden">
        <ButtonLink href={back} variant="secondary">
          {format(texts.payroll.runs.title, { no: x.document_no })}
        </ButtonLink>
        {x.status === 'approved' && (
          <PrintButton>
            <Printer aria-hidden />
            {t.print}
          </PrintButton>
        )}
      </div>
      {x.status !== 'approved' ? (
        <Alert tone="info">{t.notApproved}</Alert>
      ) : (
        x.slips.map((s) => <Payslip key={s.employee.id} company={ctx.company.name} run={x} slip={s} />)
      )}
    </div>
  )
}
