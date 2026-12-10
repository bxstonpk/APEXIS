import type { Metadata } from 'next'
import { texts } from '@/config'
import { OpeningNewPage } from '@/features/purchasing/openingPages'

export const metadata: Metadata = { title: texts.purchasing.openings.newTitle }

type Props = { params: Promise<{ companyId: string }> }

export default async function Page({ params }: Props) {
  const { companyId } = await params
  return <OpeningNewPage companyId={companyId} />
}
