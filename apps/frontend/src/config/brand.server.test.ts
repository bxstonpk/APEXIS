// @vitest-environment node
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { describe, expect, it } from 'vitest'
import { appConfig } from './app'
import { appWindowName } from './apps'
import { brand } from './brand'
import { texts } from './texts'
import { TOAST_EVENT, TOAST_KEY } from '@/lib/toast'

const SRC = join(__dirname, '..')

function sourceFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    if (statSync(path).isDirectory()) return sourceFiles(path)
    return /\.(ts|tsx)$/.test(name) && !/\.test\.tsx?$/.test(name) ? [path] : []
  })
}

describe('brand', () => {
  it('key ใช้เป็นชื่อ cookie / แท็บ / storage ได้', () => {
    expect(brand.key).toMatch(/^[a-z][a-z0-9]*$/)
    expect(brand.name.trim()).not.toBe('')
  })

  it('ชื่อภายในทั้งหมดมาจาก brand.key, ชื่อที่แสดงมาจาก brand.name', () => {
    expect(appConfig.cookies.session).toBe(`${brand.key}_session`)
    expect(appConfig.cookies.company).toBe(`${brand.key}_company`)
    expect(appWindowName('c1', 'sales')).toBe(`${brand.key}-c1-sales`)
    expect(TOAST_EVENT.startsWith(brand.key)).toBe(true)
    expect(TOAST_KEY.startsWith(brand.key)).toBe(true)
    expect(texts.app.name).toBe(brand.name)
    expect(texts.app.logoAlt).toContain(brand.name)
    expect(texts.footer.copyright).toContain(brand.name)
  })

  // fork เปลี่ยนแบรนด์ที่ brand.ts ที่เดียว — ชื่อเดิมต้องไม่ถูกเขียนตายในข้อความ / string ของโค้ด (คอมเมนต์ได้)
  it('ไม่มีชื่อแบรนด์เขียนตายใน string ของโค้ด', () => {
    const literal = new RegExp(`(['"\`])[^'"\`\\n]*${brand.key}[^'"\`\\n]*\\1`, 'i')
    const offenders = sourceFiles(SRC)
      .filter((f) => !f.endsWith(join('config', 'brand.ts')))
      .flatMap((f) =>
        readFileSync(f, 'utf8')
          .split('\n')
          .map((line, i) => ({ line: line.trim(), at: `${relative(SRC, f)}:${i + 1}` }))
          .filter(({ line }) => !line.startsWith('//') && !line.startsWith('*') && !line.startsWith('/*') && literal.test(line))
          .map(({ at, line }) => `${at}  ${line}`),
      )
    expect(offenders).toEqual([])
  })
})
