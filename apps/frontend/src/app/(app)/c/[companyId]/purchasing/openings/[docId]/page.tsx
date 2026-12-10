import type { Metadata } from 'next'
import { texts } from '@/config'
import { OpeningViewPage } from '@/features/purchasing/openingPages'
import type { SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.purchasing.openings.pageTitle }

type Props = { params: Promise<{ companyId: string; docId: string }>; searchParams: Promise<SearchParams> }

export default async function Page({ params, searchParams }: Props) {
  const { companyId, docId } = await params
  return <OpeningViewPage companyId={companyId} docId={docId} sp={await searchParams} />
}
