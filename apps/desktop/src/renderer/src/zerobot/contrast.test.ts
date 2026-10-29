import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

const tokens = readFileSync(join(__dirname, 'tokens.css'), 'utf8')
const styles = readFileSync(join(__dirname, 'zero-bot.css'), 'utf8')

function vars(block: string): Record<string, string> {
  return Object.fromEntries(
    [...block.matchAll(/--zb-([a-z0-9-]+):\s*(#[0-9a-f]{6})\s*;/gi)].map((m) => [m[1], m[2]])
  )
}
const light = vars(/:root\s*\{([^}]*)\}/.exec(tokens)![1])
const dark = vars(/not\(\[data-theme='light'\]\)\s*\{([^}]*)\}/.exec(tokens)![1])
const darkPinned = vars(/:root\[data-theme='dark'\]\s*\{([^}]*)\}/.exec(tokens)![1])

function lum(hex: string): number {
  const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
  const [r, g, b] = c.map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
const ratio = (a: string, b: string): number => {
  const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}

describe.each([
  ['light', light],
  ['dark', dark]
])('%s theme contrast (WCAG 2.2 AA)', (_name, t) => {
  it.each(['bg', 'surface'])('text-2 is at least 7.5:1 on %s', (surface) => {
    expect(ratio(t['text-2'], t[surface])).toBeGreaterThanOrEqual(7.5)
  })
  it.each(['bg', 'surface', 'raised'])('text and text-3 are readable on %s', (surface) => {
    expect(ratio(t['text'], t[surface])).toBeGreaterThanOrEqual(7)
    expect(ratio(t['text-3'], t[surface])).toBeGreaterThanOrEqual(4.5)
  })
  it.each(['accent', 'success', 'danger', 'warning'])('%s is at least 4.5:1 as text', (role) => {
    expect(ratio(t[role], t['bg'])).toBeGreaterThanOrEqual(4.5)
    expect(ratio(t[role], t['surface'])).toBeGreaterThanOrEqual(4.5)
  })
  it('on-accent is at least 5:1 on the accent fill', () => {
    expect(ratio(t['on-accent'], t['accent'])).toBeGreaterThanOrEqual(5)
  })
})

describe('token discipline', () => {
  it('pins the same dark values for data-theme=dark as for the system dark mode', () => {
    expect(darkPinned).toEqual(dark)
  })
  it('keeps colours out of the component stylesheet', () => {
    expect(styles).not.toMatch(/#[0-9a-f]{3,8}\b/i)
    expect(styles).not.toMatch(/rgba?\(/i)
  })
  it('uses only the three radii', () => {
    const radii = [...styles.matchAll(/border-radius:\s*([^;]+);/g)].map((m) => m[1].trim())
    for (const r of radii)
      expect(r).toMatch(/^var\(--zb-r(4|8|12)\)( var\(--zb-r(4|8|12)\))*$|^50%$|^0$/)
  })
  it('uses only the spacing scale for padding, margin and gap', () => {
    const ok = /^(0|auto|var\(--zb-s(4|8|12|16|24|32|48)\)|calc\([^;]*\)|-?\d+px)$/
    const bad = [...styles.matchAll(/(?:padding|margin|gap)[a-z-]*:\s*([^;]+);/g)]
      .flatMap((m) => m[1].trim().split(/\s+(?![^(]*\))/))
      .filter(
        (v) =>
          !ok.test(v) ||
          (/^-?\d+px$/.test(v) && ![0, 4, 8, 12, 16, 24, 32, 48].includes(Math.abs(parseInt(v))))
      )
    expect(bad).toEqual([])
  })
})
