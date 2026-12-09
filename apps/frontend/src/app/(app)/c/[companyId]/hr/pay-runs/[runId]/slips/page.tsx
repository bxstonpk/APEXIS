import type { Metadata } from 'next'
import { Alert } from '@/components'
import { texts } from '@/config'
import { contractorSlipsPrintData } from '@/features/hr/print'
import { hrApi, hrPage, type PayRun } from '@/features/hr/types'
import { loadItem } from '@/features/organization/pages'
import { TemplatedPrint } from '@/features/print-templates/TemplatedPrint'
import { PrintToolbar } from '@/features/sales/PrintToolbar'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.hr.payRuns.print.slipTitle }

/** พิมพ์ผ่านแม่แบบ hr.contractor_slip: ใบแจ้งค่าแรงรายคน 1 คนต่อหน้า (เฉพาะใบสรุปที่อนุมัติแล้ว) */
export default async function Page({ params }: { params: Promise<{ companyId: string; runId: string }> }) {
  const { companyId, runId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const res = await loadItem<PayRun>(hrApi.payRuns(companyId), runId, texts.hr.payRuns.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  const back = `${hrPage(companyId, 'pay-runs')}/${x.id}`
  if (x.status !== 'approved') {
    return (
      <div className="mx-auto flex w-full max-w-[210mm] flex-col gap-4">
        <PrintToolbar backHref={back} />
        <Alert tone="info">{texts.hr.payRuns.print.notApproved}</Alert>
      </div>
    )
  }
  return (
    <>
      <PrintToolbar backHref={back} />
      <TemplatedPrint docType="hr.contractor_slip" data={contractorSlipsPrintData(ctx.company.name, x)} />
    </>
  )
}
