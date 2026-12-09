import type { Metadata } from 'next'
import Form from 'next/form'
import Link from 'next/link'
import { Alert, Button, ButtonLink, DataTable, TextField, type Column } from '@/components'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { entryHref, faApi, faPage, faPerms, PENDING_QUERY_KEYS, PURCHASE_DOC_PERMS, purchaseDocHref, type SourceLine } from '@/features/assets/types'
import { ListHeader, RefText } from '@/features/lists/ListParts'
import { NoPermission, RefFilter } from '@/features/organization/pages'
import { dateText } from '@/features/sales/Views'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { loadRef } from '@/lib/server/list'
import { param, pickQuery, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.assets.pending.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/**
 * รายการซื้อรอขึ้นทะเบียน — บรรทัดเดบิตบัญชีราคาทุนของหมวดที่ยังขึ้นทะเบียนไม่ครบ (?category_id=&from=&to=)
 * "ขึ้นทะเบียน" เปิดฟอร์มขึ้นทะเบียนที่เลือกรายการนี้ไว้แล้ว
 */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, faPerms.assetManage)) return <NoPermission />
  const t = texts.assets.pending
  const c = t.columns
  const query = pickQuery(sp, PENDING_QUERY_KEYS)
  const [res, category] = await Promise.all([
    backendGet<SourceLine[]>(faApi.sources(companyId), new URLSearchParams(query)).then(
      (r) => ({ rows: r.data, error: null }),
      (err: unknown) => ({ rows: [] as SourceLine[], error: errorMessage(err) }),
    ),
    loadRef(faApi.categories(companyId), param(sp, 'category_id')),
  ])
  const newHref = `${faPage(companyId, 'assets')}/new`
  const canEntry = can(ctx.permissions, faPerms.entryRead)
  const money = (v: string) => <span className="tabular-nums whitespace-nowrap">{formatAmount(v)}</span>
  const what = (x: SourceLine) => {
    const items = x.document?.items ?? []
    return items.length ? items.map((i) => `${i.description || i.item.name} × ${formatAmount(i.quantity, { parens: false })}`).join(', ') : x.description
  }
  const columns: Column<SourceLine>[] = [
    { key: 'date', header: c.date, render: (x) => <span className="whitespace-nowrap">{dateText(x.date)}</span> },
    {
      key: 'document',
      header: c.document,
      render: (x) => {
        const d = x.document
        const entry = entryHref(companyId, x.entry_id, canEntry)
        if (!d) {
          const no = format(t.entry, { no: x.entry_no })
          return entry ? <Link href={entry} className="text-primary hover:underline">{no}</Link> : no
        }
        const href = purchaseDocHref(companyId, d, can(ctx.permissions, PURCHASE_DOC_PERMS[d.type]))
        return (
          <div className="min-w-40">
            <div className="font-medium">{d.supplier.name}</div>
            <div className="text-[13px] text-ink-muted">
              {t.docTypes[d.type]}{' '}
              {href ? <Link href={href} className="font-mono text-primary hover:underline">{d.document_no}</Link> : <span className="font-mono">{d.document_no}</span>}
            </div>
          </div>
        )
      },
    },
    { key: 'items', header: c.items, render: (x) => <span className="block max-w-80 [overflow-wrap:anywhere]">{what(x)}</span> },
    { key: 'category', header: c.category, hideOnMobile: true, render: (x) => <RefText value={x.category} /> },
    { key: 'amount', header: c.amount, align: 'right', hideOnMobile: true, render: (x) => money(x.amount) },
    { key: 'registered', header: c.registered, align: 'right', hideOnMobile: true, render: (x) => money(x.registered) },
    { key: 'remaining', header: c.remaining, align: 'right', render: (x) => <span className="font-semibold">{money(x.remaining)}</span> },
    {
      key: 'action',
      header: '',
      align: 'right',
      render: (x) => (
        <ButtonLink
          href={`${newHref}?${new URLSearchParams({ entry_id: x.entry_id, line_no: String(x.line_no), category_id: x.category.id })}`}
          variant="secondary"
          size="sm"
          aria-label={format(t.registerLabel, { what: what(x) })}
        >
          {t.register}
        </ButtonLink>
      ),
    },
  ]
  return (
    <>
      <ListHeader title={t.heading} count={res.error ? undefined : res.rows.length} />
      <Form action="" className="mb-3 flex flex-wrap items-end gap-2">
        <RefFilter label={texts.assets.assets.fields.category} name="category_id" source={faApi.categories(companyId)} value={category} />
        <TextField name="from" type="date" label={t.from} defaultValue={param(sp, 'from')} className="w-full sm:w-44" />
        <TextField name="to" type="date" label={t.to} defaultValue={param(sp, 'to')} className="w-full sm:w-44" />
        <Button type="submit" variant="secondary">
          {texts.common.search}
        </Button>
      </Form>
      {res.error ? (
        <Alert tone="error">{res.error}</Alert>
      ) : (
        <DataTable columns={columns} rows={res.rows} rowKey={(x) => `${x.entry_id}:${x.line_no}`} emptyText={t.empty}
          sortLabels={{ ascending: texts.common.sortAscending, descending: texts.common.sortDescending }} />
      )}
    </>
  )
}
