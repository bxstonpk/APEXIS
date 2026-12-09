import type { Metadata } from 'next'
import Link from 'next/link'
import { Badge } from '@/components'
import { texts } from '@/config'
import { CountResult, CountSheet } from '@/features/inventory/CountForms'
import { COUNT_QUERY_KEYS, COUNT_TONES, invApi, inventoryPage, invPerms, type StockCount } from '@/features/inventory/types'
import { FormPage, loadItem } from '@/features/organization/pages'
import { DocActions, type DocAction } from '@/features/sales/Actions'
import { dateText, Facts } from '@/features/sales/Views'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.inventory.counts.pageTitle }

type Props = { params: Promise<{ companyId: string; countId: string }>; searchParams: Promise<SearchParams> }

/** ใบตรวจนับ — ร่าง: กรอกยอดนับ / นำเข้า CSV / ยืนยัน / ลบ; ยืนยันแล้ว: ดูผล + ใบปรับปรุง + ยกเลิก */
export default async function Page({ params, searchParams }: Props) {
  const { companyId, countId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.inventory.counts
  const listHref = listHrefFromBack(inventoryPage(companyId, 'counts'), param(await searchParams, 'back'), COUNT_QUERY_KEYS)
  const res = await loadItem<StockCount>(invApi.counts(companyId), countId, t.notFound)
  if ('panel' in res) return res.panel
  const c = res.item
  const manage = can(ctx.permissions, invPerms.countManage)
  const post = manage && can(ctx.permissions, invPerms.documentPost)
  const actions: DocAction[] = []
  if (c.status === 'confirmed' && post) actions.push({ kind: 'patch', status: 'cancelled', label: t.actions.cancel, confirm: t.confirm.cancel, danger: true })

  return (
    <FormPage
      wide
      crumb={{ app: texts.apps.inventory.name, label: t.heading, href: listHref }}
      title={c.count_no || t.draftTitle}
      description={`${c.warehouse.code} ${c.warehouse.name} · ${dateText(c.date)}`}
      aside={
        <Badge tone={COUNT_TONES[c.status] ?? 'neutral'} dot>
          {t.statuses[c.status] ?? c.status}
        </Badge>
      }
    >
      <div className="flex flex-col gap-6">
        {actions.length > 0 && <DocActions apiPath={`${invApi.counts(companyId)}/${c.id}`} listHref={listHref} docNo={c.count_no} actions={actions} />}
        {c.status === 'draft' && manage ? (
          <CountSheet apiPath={`${invApi.counts(companyId)}/${c.id}`} itemsApi={invApi.items(companyId)} listHref={listHref} canConfirm={post} count={c} />
        ) : (
          <>
            <Facts
              items={[
                [t.fields.date, dateText(c.date)],
                [t.fields.warehouse, `${c.warehouse.code} ${c.warehouse.name}`],
                [t.fields.progress, `${c.counted_count}/${c.line_count}`],
                [t.fields.differences, String(c.difference_count)],
                [t.fields.description, c.description],
              ]}
            />
            {c.adjustment && (
              <p className="text-sm">
                {t.fields.adjustment}{' '}
                <Link href={`${inventoryPage(companyId, 'documents')}/${c.adjustment.id}`} className="font-mono text-primary hover:underline">
                  {c.adjustment.document_no}
                </Link>
              </p>
            )}
            <CountResult count={c} />
          </>
        )}
      </div>
    </FormPage>
  )
}
