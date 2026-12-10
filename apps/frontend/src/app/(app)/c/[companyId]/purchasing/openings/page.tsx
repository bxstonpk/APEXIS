import type { Metadata } from 'next'
import { texts } from '@/config'
import { OpeningListPage } from '@/features/purchasing/openingPages'
import type { SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.purchasing.openings.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  return <OpeningListPage companyId={companyId} sp={await searchParams} />
}
