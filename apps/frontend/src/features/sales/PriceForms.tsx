'use client'

import { useRef, useState, type FormEvent } from 'react'
import { ReferenceSelect, SelectField, TextField, type RefOption } from '@/components'
import { format, texts } from '@/config'
import { normalizeAmount, toUnits } from '@/features/accounting/money'
import { FormActions, FormNotices, FormSection, StatusSelect } from '@/features/forms/FormParts'
import { orNull, useResourceForm } from '@/features/forms/useResourceForm'
import { today } from '@/lib/format'
import { focusFirstInvalid, normalizeCode, requiredMessage } from '@/lib/validation'
import type { Price, PriceGroup } from './types'

const numField = '[&_input]:text-right [&_input]:tabular-nums'

// ---------------------------------------------------------------- กลุ่มราคา

/** กลุ่มราคา — body ตรงกับ POST / PUT /price-groups */
export function PriceGroupForm({ apiPath, listHref, canManage, item }: { apiPath: string; listHref: string; canManage: boolean; item?: PriceGroup }) {
  const t = texts.sales.priceGroups
  const f = t.fields
  const readOnly = !canManage
  const formRef = useRef<HTMLFormElement>(null)
  const form = useResourceForm({ apiPath, id: item?.id, listHref })
  const [v, setV] = useState({ code: item?.code ?? '', name: item?.name ?? '', status: item?.status ?? 'active' })
  const [errors, setErrors] = useState<Record<string, string>>({})

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    const errs: Record<string, string> = {}
    if (!v.code) errs.code = requiredMessage(f.code)
    if (!v.name.trim()) errs.name = requiredMessage(f.name)
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    void form.save({ code: v.code, name: v.name.trim(), status: v.status })
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={form.formError} readOnly={readOnly} />
      <FormSection title={t.section}>
        <TextField label={f.code} required value={v.code} maxLength={20} disabled={readOnly || !!item} error={errors.code}
          onChange={(e) => setV((s) => ({ ...s, code: normalizeCode(e.target.value) }))} />
        <TextField label={f.name} required value={v.name} maxLength={200} disabled={readOnly} error={errors.name}
          onChange={(e) => setV((s) => ({ ...s, name: e.target.value }))} />
        {item && <StatusSelect value={v.status} disabled={readOnly} onChange={(status) => setV((s) => ({ ...s, status: status as PriceGroup['status'] }))} />}
      </FormSection>
      <FormActions listHref={listHref} canManage={canManage} canDelete={!!item && item.customer_count === 0} busy={form.busy}
        onDelete={() => form.remove(format(t.deleteConfirm, { code: item?.code ?? '' }))} />
    </form>
  )
}

// ---------------------------------------------------------------- ราคาขาย

type Target = 'group' | 'customer'

/**
 * ราคาขาย — สร้าง: สินค้า + กลุ่มราคา หรือ ลูกค้า; แก้ไข: เฉพาะราคา / รวม VAT / ช่วงวันที่
 * (เปลี่ยนสินค้าหรือผู้ใช้ราคา = ลบแล้วเพิ่มใหม่)
 */
export function PriceForm({ apiPath, itemsApi, groupsApi, customersApi, listHref, canManage, item, preset }: {
  apiPath: string
  itemsApi: string
  groupsApi: string
  customersApi: string
  listHref: string
  canManage: boolean
  item?: Price
  /** หน้าเพิ่มใหม่ที่เปิดจากกลุ่ม / ลูกค้า / สินค้า */
  preset?: { item?: RefOption | null; group?: RefOption | null; customer?: RefOption | null }
}) {
  const t = texts.sales.prices
  const f = t.fields
  const er = t.errors
  const readOnly = !canManage
  const locked = readOnly || !!item
  const formRef = useRef<HTMLFormElement>(null)
  const form = useResourceForm({ apiPath, id: item?.id, listHref })
  const [target, setTarget] = useState<Target>(item ? (item.customer ? 'customer' : 'group') : preset?.customer ? 'customer' : 'group')
  const [product, setProduct] = useState<RefOption | null>(item?.item ?? preset?.item ?? null)
  const [group, setGroup] = useState<RefOption | null>(item?.price_group ?? preset?.group ?? null)
  const [customer, setCustomer] = useState<RefOption | null>(item?.customer ?? preset?.customer ?? null)
  const [v, setV] = useState({
    price: item?.unit_price ?? '',
    includesVat: item?.price_includes_vat ?? false,
    from: item?.valid_from ?? today(),
    to: item?.valid_to ?? '',
  })
  const [errors, setErrors] = useState<Record<string, string>>({})

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    const errs: Record<string, string> = {}
    if (!item) {
      if (!product) errs.item = er.item
      if (target === 'group' && !group) errs.group = er.group
      if (target === 'customer' && !customer) errs.customer = er.customer
    }
    const price = normalizeAmount(v.price)
    if (!price || toUnits(price) < 0n) errs.price = er.price
    if (!v.from) errs.from = er.from
    if (v.from && v.to && v.to < v.from) errs.to = er.period
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    const body: Record<string, unknown> = { unit_price: price, price_includes_vat: v.includesVat, valid_from: v.from, valid_to: orNull(v.to) }
    if (!item) {
      body.item_id = product!.id
      body[target === 'group' ? 'price_group_id' : 'customer_id'] = (target === 'group' ? group : customer)!.id
    }
    void form.save(body)
  }

  const targetOptions = (['group', 'customer'] as const).map((k) => ({ value: k, label: t.targets[k] ?? k }))
  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={form.formError} readOnly={readOnly} />
      <FormSection title={t.sections.price}>
        <ReferenceSelect label={f.item} required source={itemsApi} params={{ status: 'active' }} value={product} onChange={setProduct}
          disabled={locked} error={errors.item} texts={texts.reference} className="sm:col-span-2" />
        <SelectField label={f.target} value={target} options={targetOptions} disabled={locked} onChange={(e) => setTarget(e.target.value as Target)} />
        {target === 'group' ? (
          <ReferenceSelect label={f.priceGroup} required source={groupsApi} params={{ status: 'active' }} value={group} onChange={setGroup}
            disabled={locked} error={errors.group} texts={texts.reference} />
        ) : (
          <ReferenceSelect label={f.customer} required source={customersApi} params={{ status: 'active' }} value={customer} onChange={setCustomer}
            disabled={locked} error={errors.customer} texts={texts.reference} />
        )}
        <TextField label={f.unitPrice} required inputMode="decimal" value={v.price} disabled={readOnly} error={errors.price} className={numField}
          onChange={(e) => setV((s) => ({ ...s, price: e.target.value }))} />
        <label className="flex cursor-pointer items-center gap-3 self-end pb-2.5">
          <input type="checkbox" checked={v.includesVat} disabled={readOnly} onChange={(e) => setV((s) => ({ ...s, includesVat: e.target.checked }))}
            className="size-4 accent-primary" />
          <span className="text-sm font-medium">{f.includesVat}</span>
        </label>
      </FormSection>
      <FormSection title={t.sections.period}>
        <TextField label={f.validFrom} required type="date" value={v.from} disabled={readOnly} error={errors.from}
          onChange={(e) => setV((s) => ({ ...s, from: e.target.value }))} />
        <TextField label={f.validTo} type="date" value={v.to} min={v.from || undefined} disabled={readOnly} error={errors.to}
          onChange={(e) => setV((s) => ({ ...s, to: e.target.value }))} />
      </FormSection>
      <FormActions listHref={listHref} canManage={canManage} canDelete={!!item} busy={form.busy} onDelete={() => form.remove(t.deleteConfirm)} />
    </form>
  )
}
