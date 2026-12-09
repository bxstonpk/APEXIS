import type { Metadata } from 'next'
import { Alert } from '@/components'
import { texts } from '@/config'
import { loadItem } from '@/features/organization/pages'
import { payslipsPrintData } from '@/features/payroll/print'
import { payrollApi, payrollPage, type PayrollRun } from '@/features/payroll/types'
import { TemplatedPrint } from '@/features/print-templates/TemplatedPrint'
import { PrintToolbar } from '@/features/sales/PrintToolbar'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.payroll.payslip.pageTitle }

type Props = { params: Promise<{ companyId: string; runId: string }> }

/** สลิปเงินเดือนของทั้งงวดผ่านแม่แบบ hr.payslip — 1 คนต่อหน้า (เฉพาะงวดที่อนุมัติแล้ว) */
export default async function Page({ params }: Props) {
  const { companyId, runId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const res = await loadItem<PayrollRun>(payrollApi.runs(companyId), runId, texts.payroll.runs.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  const back = `${payrollPage(companyId, 'runs')}/${x.id}`
  if (x.status !== 'approved') {
    return (
      <div className="mx-auto flex w-full max-w-[210mm] flex-col gap-4">
        <PrintToolbar backHref={back} />
        <Alert tone="info">{texts.payroll.payslip.notApproved}</Alert>
      </div>
    )
  }
  return (
    <>
      <PrintToolbar backHref={back} />
      <TemplatedPrint docType="hr.payslip" data={payslipsPrintData(ctx.company.name, x)} />
    </>
  )
}
