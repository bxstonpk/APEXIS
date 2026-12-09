import type { Metadata } from 'next'
import Form from 'next/form'
import { Button, SelectField, type Column } from '@/components'
import { format, texts } from '@/config'
import { TableSection } from '@/features/assets/Views'
import { DeleteImportButton } from '@/features/finance/ReconWorkspace'
import { StatementImporter } from '@/features/finance/ReconImport'
import { reconApi, reconPerms, workspaceHref, type ImportFormat, type StatementImport } from '@/features/finance/reconcile'
import { bankOptions, loadBankAccounts } from '@/features/finance/reconcileServer'
import { FormPage } from '@/features/organization/pages'
import { MessagePanel } from '@/features/shell'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.finance.reconcile.importPage.title }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** นำเข้าไฟล์ CSV ของธนาคาร (?cash_account_id=) + ไฟล์ที่นำเข้าแล้วของบัญชี */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.finance.reconcile
  const p = t.importPage
  const accounts = await loadBankAccounts(companyId)
  if (accounts.length === 0) return <MessagePanel title={t.noBankAccounts} />
  const account = accounts.find((a) => a.id === param(sp, 'cash_account_id'))?.id ?? accounts[0]!.id
  const [fmt, imports] = await Promise.all([
    backendGet<ImportFormat | null>(reconApi.format(companyId, account)).then((r) => r.data),
    backendGet<StatementImport[]>(reconApi.imports(companyId), new URLSearchParams({ cash_account_id: account })).then((r) => r.data),
  ])
  const canManage = can(ctx.permissions, reconPerms.manage)
  const columns: Column<StatementImport>[] = [
    { key: 'file', header: p.file, render: (x) => <span className="break-all">{x.file_name || '–'}</span> },
    {
      key: 'range',
      header: p.range,
      render: (x) => <span className="whitespace-nowrap">{x.first_date ? `${formatDate(x.first_date)} – ${formatDate(x.last_date)}` : '–'}</span>,
    },
    { key: 'lines', header: p.lineCount, align: 'right', render: (x) => <span className="tabular-nums">{format(p.lines, { n: x.lines })}</span> },
    { key: 'at', header: p.importedAt, hideOnMobile: true, render: (x) => <span className="whitespace-nowrap">{formatDate(x.created_at)}</span> },
    ...(canManage ? [{ key: 'delete', header: '', align: 'right' as const, render: (x: StatementImport) => <DeleteImportButton companyId={companyId} id={x.id} name={x.file_name} /> }] : []),
  ]
  const back = workspaceHref(companyId, account)
  return (
    <FormPage crumb={{ app: texts.apps.finance.name, label: t.heading, href: back }} title={p.title} wide>
      <div className="flex flex-col gap-6">
        <Form action="" className="flex flex-wrap items-end gap-2">
          <SelectField name="cash_account_id" label={t.account} defaultValue={account} options={bankOptions(accounts)} />
          <Button type="submit" variant="secondary">
            {t.show}
          </Button>
        </Form>
        {canManage && <StatementImporter key={account} companyId={companyId} accountId={account} initialFormat={fmt} doneHref={back} />}
        <TableSection<StatementImport> id="recon-imports" title={p.history} rows={imports} rowKey={(x) => x.id} columns={columns} />
      </div>
    </FormPage>
  )
}
