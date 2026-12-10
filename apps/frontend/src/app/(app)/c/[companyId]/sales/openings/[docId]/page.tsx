import type { Metadata } from 'next'
import { texts } from '@/config'
import { OpeningViewPage } from '@/features/sales/openingPages'
import type { SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.sales.openings.pageTitle }

type Props = { params: Promise<{ companyId: string; docId: string }>; searchParams: Promise<SearchParams> }

export default async function Page({ params, searchParams }: Props) {
  const { companyId, docId } = await params
  return <OpeningViewPage companyId={companyId} docId={docId} sp={await searchParams} />
}
