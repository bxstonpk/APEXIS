import { Scale } from 'lucide-react'
import type { Metadata } from 'next'
import Form from 'next/form'
import Link from 'next/link'
import { Badge, Button, ButtonLink, PageHeader, SelectField, type Column } from '@/components'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { yearOptions } from '@/features/assets/types'
import { RECON_QUERY_KEYS, reconApi, reconPage, type ReconSummary } from '@/features/finance/reconcile'
import { bankOptions, loadBankAccounts } from '@/features/finance/reconcileServer'
import { monthLabel } from '@/features/finance/tax'
import { ListView, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { statusFilterOptions } from '@/features/organization/resources'
import { formatDate, today } from '@/lib/format'
import { getCompanyContext } from '@/lib/server/company'
import { loadList } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.finance.reconcile.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** ประวัติการกระทบยอดธนาคาร (เอกสารรายเดือนที่ปิดแล้ว / เปิดใหม่) + ทางเข้าหน้ากระทบยอด */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.finance.reconcile
  const c = t.columns
  const path = reconPage(companyId)
  const [list, accounts] = await Promise.all([loadList<ReconSummary>(reconApi.reconciliations(companyId), sp, RECON_QUERY_KEYS), loadBankAccounts(companyId)])
  const account = param(sp, 'cash_account_id')
  const columns: Column<ReconSummary>[] = [
    {
      key: 'period',
      header: c.period,
      sortKey: 'period',
      render: (x) => (
        <Link href={rowHref(path, x.id, list.query)} className={`${rowLinkClass} whitespace-nowrap`}>
          {monthLabel(x.period)}
        </Link>
      ),
    },
    {
      key: 'account',
      header: c.account,
      render: (x) => (
        <span className="inline-flex items-baseline gap-1.5">
          <span className="font-mono text-[13px]">{x.cash_account.code}</span>
          <span>{x.cash_account.name}</span>
        </span>
      ),
    },
    { key: 'statement', header: c.statementBalance, align: 'right', hideOnMobile: true, render: (x) => <span className="tabular-nums">{formatAmount(x.totals.statement_balance)}</span> },
    { key: 'book', header: c.bookBalance, align: 'right', render: (x) => <span className="tabular-nums">{formatAmount(x.totals.book_balance)}</span> },
    { key: 'items', header: c.items, align: 'right', hideOnMobile: true, render: (x) => <span className="tabular-nums">{x.item_count}</span> },
    { key: 'closed', header: c.closedAt, sortKey: 'closed_at', hideOnMobile: true, render: (x) => <span className="whitespace-nowrap">{formatDate(x.closed_at)}</span> },
    {
      key: 'status',
      header: texts.common.status,
      render: (x) => (
        <Badge tone={x.status === 'closed' ? 'success' : 'neutral'} dot>
          {t.statuses[x.status] ?? x.status}
        </Badge>
      ),
    },
  ]
  const workspace = `${path}/workspace${account ? `?cash_account_id=${account}` : ''}`
  return (
    <>
      <PageHeader
        title={t.history}
        description={list.error ? undefined : format(texts.common.count, { n: list.meta.total.toLocaleString('th-TH') })}
        actions={
          <ButtonLink href={workspace}>
            <Scale aria-hidden />
            {t.open}
          </ButtonLink>
        }
      />
      <Form action="" className="mb-3 flex flex-wrap items-end gap-2">
        <SelectField name="cash_account_id" label={t.account} defaultValue={account} options={[{ value: '', label: texts.common.all }, ...bankOptions(accounts)]} />
        <SelectField name="year" label={t.year} defaultValue={param(sp, 'year')} options={[{ value: '', label: texts.common.all }, ...yearOptions(Number(today().slice(0, 4)))]} />
        <SelectField name="status" label={texts.common.status} defaultValue={param(sp, 'status')} options={statusFilterOptions(t.statuses)} />
        {param(sp, 'page_size') && <input type="hidden" name="page_size" value={param(sp, 'page_size')} />}
        <Button type="submit" variant="secondary">
          {texts.common.search}
        </Button>
      </Form>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || '-period'} />
    </>
  )
}
