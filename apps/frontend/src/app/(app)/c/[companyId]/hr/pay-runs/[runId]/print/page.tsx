import type { Metadata } from 'next'
import { texts } from '@/config'
import { payRunPrintData } from '@/features/hr/print'
import { hrApi, hrPage, type PayRun } from '@/features/hr/types'
import { loadItem } from '@/features/organization/pages'
import { TemplatedPrint } from '@/features/print-templates/TemplatedPrint'
import { PrintToolbar } from '@/features/sales/PrintToolbar'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.hr.payRuns.print.title }

/** พิมพ์ A4 ผ่านแม่แบบ hr.pay_run: ใบสรุปค่าแรงผู้รับเหมา — 1 แถวต่อคน + ยอดรวม + ลงนาม */
export default async function Page({ params }: { params: Promise<{ companyId: string; runId: string }> }) {
  const { companyId, runId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const res = await loadItem<PayRun>(hrApi.payRuns(companyId), runId, texts.hr.payRuns.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  return (
    <>
      <PrintToolbar backHref={`${hrPage(companyId, 'pay-runs')}/${x.id}`} />
      <TemplatedPrint docType="hr.pay_run" data={payRunPrintData(ctx.company.name, x)} />
    </>
  )
}
