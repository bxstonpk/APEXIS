import { CircleAlert, CircleCheck } from 'lucide-react'
import type { Metadata } from 'next'
import Link from 'next/link'
import { Alert } from '@/components'
import { texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { OpeningBalanceForm } from '@/features/accounting/OpeningBalance'
import { ledgerApi, ledgerPage, perms, type OpeningBalances, type Ref } from '@/features/accounting/types'
import { formatDate } from '@/lib/format'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.openingBalance.pageTitle }

/**
 * งบทดลองยกมา — ยังไม่ลง: ฟอร์มกรอก / นำเข้า CSV (ต้องมีสิทธิ์ลง + ผ่านรายการ);
 * ลงแล้ว: สรุปรายการยกมา (แก้ = กลับรายการในหน้ารายการบัญชีแล้วลงใหม่) — ทั้งสองแบบแสดงยอดบัญชีพัก
 */
export default async function OpeningBalancePage({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.openingBalance
  const res = await backendGet<OpeningBalances>(ledgerApi.openingBalances(companyId)).then(
    (r) => ({ data: r.data }),
    (err: unknown) => ({ error: errorMessage(err) }),
  )
  if ('error' in res) return <Alert tone="error">{res.error}</Alert>
  const { entry, suspense } = res.data
  const canPost = can(ctx.permissions, perms.entryManage) && can(ctx.permissions, perms.entryPost)
  const journals = !entry && canPost ? await backendGet<Ref[]>(`${ledgerApi.journals(companyId)}?status=active&page_size=100`).then((r) => r.data, () => []) : []
  const entries = ledgerPage.entries(companyId)

  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-[22px] leading-tight font-semibold tracking-tight">{t.heading}</h1>

      {entry && (
        <section aria-labelledby="opening-entry" className="flex flex-col gap-3 rounded-(--radius-panel) border border-line bg-surface p-5 shadow-card">
          <h2 id="opening-entry" className="text-[15px] font-semibold">
            {t.sections.entry}
          </h2>
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
            <dt className="text-ink-muted">{t.entryNo}</dt>
            <dd>
              <Link href={`${entries}/${entry.id}`} className="font-mono text-[13px] text-primary hover:underline">
                {entry.entry_no}
              </Link>
            </dd>
            <dt className="text-ink-muted">{t.fields.date}</dt>
            <dd>{formatDate(entry.date)}</dd>
            <dt className="text-ink-muted">{t.total}</dt>
            <dd className="tabular-nums">{formatAmount(entry.total_debit)}</dd>
          </dl>
        </section>
      )}

      <section aria-labelledby="opening-suspense" className="flex flex-col gap-2 rounded-(--radius-panel) border border-line bg-surface p-5 shadow-card">
        <h2 id="opening-suspense" className="text-[15px] font-semibold">
          {t.sections.suspense}
        </h2>
        {suspense.length === 0 ? (
          <p className="flex items-center gap-2 text-sm">
            <CircleCheck aria-hidden className="size-4 text-success" />
            {t.suspenseZero}
          </p>
        ) : (
          <ul className="flex flex-col gap-1.5">
            {suspense.map((s) => (
              <li key={s.account.id} className="flex items-center gap-2 text-sm tabular-nums">
                <CircleAlert aria-hidden className="size-4 text-warning" />
                <span className="font-mono text-[13px]">{s.account.code}</span>
                <span>{s.account.name}</span>
                <span className="ml-auto">{formatAmount(s.balance)}</span>
              </li>
            ))}
          </ul>
        )}
      </section>

      {!entry && canPost && (
        <OpeningBalanceForm
          api={{ openings: ledgerApi.openingBalances(companyId), accounts: ledgerApi.accounts(companyId), journals: ledgerApi.journals(companyId) }}
          defaultJournal={journals.find((j) => j.code === 'GEN') ?? null}
        />
      )}
    </div>
  )
}
