import { redirectToFirstMenu } from '@/features/shell/appRoutes'

export default async function HrIndexPage({ params }: { params: Promise<{ companyId: string }> }) {
  return redirectToFirstMenu((await params).companyId, 'hr')
}
