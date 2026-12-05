'use client'

import { useMemo, useRef, type KeyboardEvent, type Ref } from 'react'
import { cx } from '@/lib/cx'

/** สีของโค้ด (คลาสคงที่ — Tailwind สแกนได้) */
const TOK = {
  tag: 'text-[#1d4ed8]',
  attr: 'text-[#9a3412]',
  str: 'text-[#15803d]',
  comment: 'text-[#6b7280] italic',
  hbs: 'rounded-sm bg-[#f3e8ff] text-[#7e22ce]',
  prop: 'text-[#0e7490]',
  selector: 'text-[#b45309]',
} as const

const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
const span = (cls: string, s: string) => `<span class="${cls}">${esc(s)}</span>`

/** CSS ใน <style>: selector ก่อน { และชื่อ property ก่อน : */
function css(text: string): string {
  return text.replace(/([^{};]+)(?=\{)|([\w-]+)(?=\s*:)|([^]+?)/g, (_m, sel: string | undefined, prop: string | undefined, rest: string | undefined) => {
    if (sel !== undefined) return sel.trim() ? span(TOK.selector, sel) : esc(sel)
    if (prop !== undefined) return span(TOK.prop, prop)
    return esc(rest ?? '')
  })
}

/**
 * ระบายสี HTML ของแม่แบบ (comment / {{ Handlebars }} / แท็ก / attribute / ค่าในเครื่องหมายคำพูด / CSS ใน <style>)
 * คืน HTML ที่ escape แล้ว — ใช้แสดงซ้อนใต้ textarea เท่านั้น
 */
export function highlightTemplate(src: string): string {
  const re = /(<!--[^]*?-->)|(\{\{\{?[^]*?\}?\}\})|(<\/?[A-Za-z][\w:-]*)|(\/?>)|("[^"]*"|'[^']*')|([A-Za-z_:@][\w:.-]*)(?=\s*=)/g
  let out = ''
  let last = 0
  let inTag = false
  let inStyle = false
  let openTag = ''
  const plain = (s: string) => (inStyle && !inTag ? css(s) : esc(s))
  for (let m = re.exec(src); m; m = re.exec(src)) {
    const [all, comment, hbs, tag, close, str, attr] = m
    out += plain(src.slice(last, m.index))
    last = m.index + all.length
    if (comment) out += span(TOK.comment, comment)
    else if (hbs) out += span(TOK.hbs, hbs)
    else if (tag) {
      inTag = true
      openTag = tag.toLowerCase()
      if (openTag === '</style') inStyle = false
      out += span(TOK.tag, tag)
    } else if (close) {
      if (inTag) {
        inTag = false
        if (openTag === '<style') inStyle = true
        out += span(TOK.tag, close)
      } else out += plain(close)
    } else if (str) out += inTag ? span(TOK.str, str) : plain(str)
    else if (attr) out += inTag ? span(TOK.attr, attr) : plain(attr)
  }
  return out + plain(src.slice(last))
}

const METRICS = 'px-4 py-3 font-mono text-[13px] leading-[1.6rem] whitespace-pre [tab-size:2]'

/**
 * ช่องแก้โค้ด: textarea โปร่งใสซ้อนบนโค้ดที่ระบายสี (ตัวอักษร / ระยะเท่ากันทุกจุด) + เลขบรรทัด — เลื่อนพร้อมกัน
 * Tab = เว้น 2 ช่อง (Esc แล้ว Tab = ออกจากช่อง)
 */
export function CodeEditor({ value, onChange, readOnly, label, invalid, describedBy, textareaRef, className }: {
  value: string
  onChange: (v: string) => void
  readOnly?: boolean
  label: string
  invalid?: boolean
  describedBy?: string
  textareaRef?: Ref<HTMLTextAreaElement>
  className?: string
}) {
  const pre = useRef<HTMLPreElement>(null)
  const gutter = useRef<HTMLDivElement>(null)
  const escaped = useRef(false)
  const lines = useMemo(() => value.split('\n').length, [value])
  // บรรทัดสุดท้ายว่าง: ใส่ช่องว่างให้ <pre> สูงเท่า textarea
  const html = useMemo(() => highlightTemplate(value) + (value.endsWith('\n') || value === '' ? ' ' : ''), [value])

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === 'Escape') escaped.current = true
    if (e.key !== 'Tab' || readOnly || escaped.current || e.shiftKey) {
      if (e.key === 'Tab') escaped.current = false
      return
    }
    e.preventDefault()
    const el = e.currentTarget
    const { selectionStart: s, selectionEnd: end } = el
    onChange(value.slice(0, s) + '  ' + value.slice(end))
    requestAnimationFrame(() => el.setSelectionRange(s + 2, s + 2))
  }

  return (
    <div className={cx('flex overflow-hidden rounded-(--radius-panel) border bg-[#fbfcfd]', invalid ? 'border-danger' : 'border-line', className)}>
      <div ref={gutter} aria-hidden className="w-12 shrink-0 select-none overflow-hidden border-r border-line bg-subtle py-3 pr-2 text-right font-mono text-[12px] leading-[1.6rem] text-ink-subtle tabular-nums">
        {Array.from({ length: lines }, (_, i) => (
          <div key={i}>{i + 1}</div>
        ))}
      </div>
      <div className="relative min-w-0 flex-1">
        <pre ref={pre} aria-hidden className={cx(METRICS, 'pointer-events-none absolute inset-0 m-0 overflow-hidden text-ink')} dangerouslySetInnerHTML={{ __html: html }} />
        <textarea
          ref={textareaRef}
          aria-label={label}
          aria-invalid={invalid || undefined}
          aria-describedby={describedBy}
          value={value}
          readOnly={readOnly}
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          wrap="off"
          onChange={(e) => onChange(e.target.value)}
          onKeyDown={onKeyDown}
          onScroll={(e) => {
            const { scrollTop, scrollLeft } = e.currentTarget
            if (pre.current) {
              pre.current.scrollTop = scrollTop
              pre.current.scrollLeft = scrollLeft
            }
            if (gutter.current) gutter.current.scrollTop = scrollTop
          }}
          className={cx(
            METRICS,
            'absolute inset-0 h-full w-full resize-none overflow-auto bg-transparent text-transparent caret-ink outline-none selection:bg-primary/20 focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:ring-inset',
          )}
        />
      </div>
    </div>
  )
}
