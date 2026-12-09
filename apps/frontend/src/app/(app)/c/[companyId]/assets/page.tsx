import { redirectToFirstMenu } from '@/features/shell/appRoutes'

export default async function AssetsIndexPage({ params }: { params: Promise<{ companyId: string }> }) {
  return redirectToFirstMenu((await params).companyId, 'assets')
}
