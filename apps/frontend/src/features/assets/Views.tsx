import type { ReactNode } from 'react'
import { Badge, DataTable, type Column } from '@/components'
import { texts } from '@/config'
import { ASSET_TONES, RUN_TONES } from './types'

export function AssetStatus({ status }: { status: string }) {
  return (
    <Badge tone={ASSET_TONES[status] ?? 'neutral'} dot>
      {texts.assets.statuses[status] ?? status}
    </Badge>
  )
}

export function RunStatus({ status }: { status: string }) {
  return (
    <Badge tone={RUN_TONES[status] ?? 'neutral'} dot>
      {texts.assets.runStatuses[status] ?? status}
    </Badge>
  )
}

/** ตารางอ่านอย่างเดียวพร้อมหัวข้อ (ประวัติค่าเสื่อม / การโอนย้าย / รายการของงวดค่าเสื่อม) */
export function TableSection<T>({ id, title, columns, rows, rowKey, empty, foot }: {
  id: string
  title: string
  columns: readonly Column<T>[]
  rows: readonly T[]
  rowKey: (row: T) => string
  empty?: string
  foot?: ReactNode
}) {
  return (
    <section aria-labelledby={id} className="flex min-w-0 flex-col gap-3">
      <h2 id={id} className="text-[15px] font-semibold">
        {title}
      </h2>
      <div className="overflow-hidden rounded-(--radius-panel) border border-line bg-surface shadow-card">
        <DataTable
          bare
          columns={columns}
          rows={rows}
          rowKey={rowKey}
          emptyText={empty ?? texts.common.empty}
          sortLabels={{ ascending: texts.common.sortAscending, descending: texts.common.sortDescending }}
        />
        {foot}
      </div>
    </section>
  )
}
