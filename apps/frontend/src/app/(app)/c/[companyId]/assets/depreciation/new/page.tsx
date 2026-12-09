import type { Metadata } from 'next'
import Form from 'next/form'
import { Alert, Button, SelectField } from '@/components'
import { texts } from '@/config'
import { formatAmount, toUnits } from '@/features/accounting/money'
import { PostRunButton } from '@/features/assets/Actions'
import { faApi, faPage, faPerms, nextPeriod, periodText, yearOptions, type RunLine, type RunPreview, type RunRow } from '@/features/assets/types'
import { TableSection } from '@/features/assets/Views'
import { RefText } from '@/features/lists/ListParts'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { dateText, Facts } from '@/features/sales/Views'
import { today } from '@/lib/format'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.assets.runs.newTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/**
 * คำนวณค่าเสื่อมของงวด ?year=&month= (ไม่ระบุ = งวดถัดจากงวดล่าสุดที่ลงบัญชี) → ตรวจรายการ → ลงบัญชี
 * ยอดของงวด = ค่าเสื่อมสะสมตามตาราง ณ สิ้นเดือน − ค่าเสื่อมสะสมที่ลงบัญชีแล้ว
 */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, faPerms.depreciationPost)) return <NoPermission />
  const t = texts.assets.runs
  const f = t.fields
  const path = faPage(companyId, 'depreciation')
  let period = { year: Number(param(sp, 'year')), month: Number(param(sp, 'month')) }
  if (!(period.year > 0 && period.month >= 1 && period.month <= 12)) {
    const latest = await backendGet<RunRow[]>(faApi.runs(companyId), new URLSearchParams({ status: 'posted', page_size: '1' })).then(
      (r) => r.data[0] ?? null,
      () => null,
    )
    period = nextPeriod(latest, today())
  }
  const res = await backendGet<RunPreview>(`${faApi.runs(companyId)}/preview`, new URLSearchParams({ year: String(period.year), month: String(period.month) })).then(
    (r) => ({ preview: r.data }),
    (err: unknown) => ({ error: errorMessage(err) }),
  )
  const months = texts.company.months.map((label, i) => ({ value: String(i + 1), label }))
  const money = (v: string) => <span className="tabular-nums whitespace-nowrap">{formatAmount(v)}</span>
  return (
    <FormPage crumb={{ app: texts.apps.assets.name, label: t.heading, href: path }} title={t.newTitle}>
      <div className="flex flex-col gap-6">
        <Form action="" className="flex flex-wrap items-end gap-2 rounded-(--radius-panel) border border-line bg-surface p-4 shadow-card">
          <SelectField name="month" label={f.month} defaultValue={String(period.month)} options={months} />
          <SelectField name="year" label={f.year} defaultValue={String(period.year)} options={yearOptions(Number(today().slice(0, 4)))} />
          <Button type="submit" variant="secondary">
            {t.show}
          </Button>
        </Form>
        {'error' in res ? (
          <Alert tone="error">{res.error}</Alert>
        ) : (
          <>
            <Facts
              items={[
                [f.period, periodText(res.preview.year, res.preview.month)],
                [f.date, dateText(res.preview.date)],
                [f.assets, String(res.preview.lines.length)],
                [f.total, <span key="t" className="font-semibold tabular-nums">{formatAmount(res.preview.total)}</span>],
              ]}
            />
            {toUnits(res.preview.total) > 0n && (
              <PostRunButton apiPath={faApi.runs(companyId)} runsPath={path} year={res.preview.year} month={res.preview.month} total={res.preview.total} />
            )}
            <TableSection<RunLine>
              id="fa-preview"
              title={t.heading}
              rows={res.preview.lines}
              rowKey={(l) => l.asset.id}
              columns={[
                { key: 'asset', header: t.columns.asset, render: (l) => <RefText value={l.asset} /> },
                { key: 'category', header: t.columns.category, hideOnMobile: true, render: (l) => l.category.name },
                { key: 'department', header: t.columns.department, hideOnMobile: true, render: (l) => <RefText value={l.department} /> },
                { key: 'amount', header: t.columns.amount, align: 'right', render: (l) => money(l.amount) },
              ]}
            />
          </>
        )}
      </div>
    </FormPage>
  )
}
