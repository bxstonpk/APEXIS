'use client'

import { ReferenceSelect } from '@/components'
import { texts } from '@/config'

export type PickOption = { value: string; label: string; code?: string }

/**
 * เลือกจากรายการที่โหลดมาแล้วในหน้า ผ่านหน้าต่างค้นหา (modal เดียวกับ ReferenceSelect) — แทน SelectField ของข้อมูลอ้างอิง
 * options ที่ value ว่างถูกข้าม (ล้างค่าด้วยปุ่ม ×); placeholder = ข้อความของตัวเลือกว่างถ้ามี
 */
export function PickField({ label, value, options, onChange, error, disabled, hideLabel, required, className, name }: {
  label: string
  value: string
  options: readonly PickOption[]
  onChange: (value: string) => void
  error?: string
  disabled?: boolean
  hideLabel?: boolean
  required?: boolean
  className?: string
  name?: string
}) {
  const items = options.filter((o) => o.value !== '').map((o) => ({ id: o.value, code: o.code ?? '', name: o.label }))
  const empty = options.find((o) => o.value === '')
  return (
    <ReferenceSelect
      label={label}
      items={items}
      value={items.find((i) => i.id === value) ?? null}
      onChange={(r) => onChange(r?.id ?? '')}
      error={error}
      disabled={disabled}
      hideLabel={hideLabel}
      required={required}
      className={className}
      name={name}
      texts={{ ...texts.reference, placeholder: empty?.label ?? texts.reference.placeholder }}
    />
  )
}
