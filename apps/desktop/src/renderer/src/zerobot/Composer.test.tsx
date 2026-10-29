// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { CommandPalette } from './CommandPalette'
import { Composer, type ComposerProps } from './Composer'
import { act, byRole, cleanup, click, key, mount } from './testing'

afterEach(cleanup)

const props = (over: Partial<ComposerProps> = {}): ComposerProps => ({
  running: false,
  options: [
    {
      id: 'model',
      name: 'Model',
      category: 'model',
      currentValue: 'fast',
      values: [
        { value: 'fast', name: 'Fast' },
        { value: 'deep', name: 'Deep' }
      ]
    }
  ],
  agentName: 'Claude',
  usage: { used: 1200, size: 200000, cost: { amount: 0.05, currency: 'USD' } },
  commands: [{ name: 'compact', description: 'Compact context' }, { name: 'clear' }],
  canAttachImage: false,
  onSend: vi.fn(),
  onStop: vi.fn(),
  onConfig: vi.fn(),
  ...over
})

function type(el: HTMLTextAreaElement | HTMLInputElement, value: string): void {
  const proto =
    el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
  act(() => {
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event('input', { bubbles: true }))
  })
}
const field = (c: HTMLElement): HTMLTextAreaElement =>
  byRole(c, 'textbox', 'Message')[0] as HTMLTextAreaElement

describe('Composer', () => {
  it('sends trimmed text on Enter and clears; Shift+Enter and empty text do not send', () => {
    const p = props()
    const m = mount(<Composer {...p} />)
    key(field(m.container), 'Enter')
    expect(p.onSend).not.toHaveBeenCalled()
    type(field(m.container), '  fix it ')
    key(field(m.container), 'Enter', { shiftKey: true })
    expect(p.onSend).not.toHaveBeenCalled()
    key(field(m.container), 'Enter')
    expect(p.onSend).toHaveBeenCalledWith('fix it', [])
    expect(field(m.container).value).toBe('')
  })

  it('turns Send into Stop while a turn runs, and Esc stops it', () => {
    const p = props({ running: true })
    const m = mount(<Composer {...p} />)
    expect(byRole(m.container, 'button', 'Send')).toHaveLength(0)
    click(byRole(m.container, 'button', 'Stop')[0])
    key(field(m.container), 'Escape')
    expect(p.onStop).toHaveBeenCalledTimes(2)
    type(field(m.container), 'ignored while running')
    key(field(m.container), 'Enter')
    expect(p.onSend).not.toHaveBeenCalled()
  })

  it('opens slash commands from the agent list and inserts the choice', () => {
    const m = mount(<Composer {...props()} />)
    type(field(m.container), '/co')
    const opts = byRole(m.container, 'option')
    expect(opts.map((o) => o.textContent)).toEqual(['/compact — Compact context'])
    click(opts[0])
    expect(field(m.container).value).toBe('/compact ')
  })

  it('lists only advertised models, prefixed by the agent, and reports changes', () => {
    const p = props()
    const m = mount(<Composer {...p} />)
    const model =
      byRole(m.container, 'select' as never)[0] ??
      m.container.querySelector('select[aria-label="Model"]')!
    expect([...(model as HTMLSelectElement).options].map((o) => o.textContent)).toEqual([
      'Claude · Fast',
      'Claude · Deep'
    ])
    act(() => {
      ;(model as HTMLSelectElement).value = 'deep'
      model.dispatchEvent(new Event('change', { bubbles: true }))
    })
    expect(p.onConfig).toHaveBeenCalledWith('model', 'deep')
    expect(m.container.querySelector('select[aria-label="Mode"]')).toBeNull()
  })

  it('shows the context percentage with a cost tooltip', () => {
    const m = mount(<Composer {...props()} />)
    const meter = m.container.querySelector('.zb-meter')!
    expect(meter.textContent).toBe('1%')
    expect(meter.getAttribute('title')).toContain('USD')
  })

  it('disables the field with one visible reason and has no Voice control', () => {
    const m = mount(
      <Composer
        {...props({ disabledReason: 'Daemon unreachable', notice: 'Claude is disconnected' })}
      />
    )
    expect(field(m.container).disabled).toBe(true)
    expect(m.container.textContent).toContain('Daemon unreachable')
    expect(m.container.textContent).toContain('Claude is disconnected')
    expect(byRole(m.container, 'button', /Voice/i)).toHaveLength(0)
  })

  it('puts a draft back in the box (Edit)', () => {
    const m = mount(<Composer {...props({ draft: { text: 'earlier text', nonce: 1 } })} />)
    expect(field(m.container).value).toBe('earlier text')
  })
})

describe('CommandPalette', () => {
  it('filters, runs on Enter and closes; Esc closes without running', () => {
    const run = vi.fn()
    const onClose = vi.fn()
    const m = mount(
      <CommandPalette
        open
        onClose={onClose}
        items={[
          { id: 'a', label: 'New thread', run },
          { id: 'b', label: 'Open Desktop', run: vi.fn() }
        ]}
      />
    )
    const input = byRole(m.container, 'textbox', 'Search commands')[0] as HTMLInputElement
    type(input, 'new')
    expect(byRole(m.container, 'option').map((o) => o.textContent)).toEqual(['New thread'])
    key(input, 'Enter')
    expect(run).toHaveBeenCalled()
    expect(onClose).toHaveBeenCalled()
    onClose.mockClear()
    key(input, 'Escape')
    expect(onClose).toHaveBeenCalled()
  })
  it('renders nothing when closed', () => {
    expect(
      mount(<CommandPalette open={false} items={[]} onClose={vi.fn()} />).container.textContent
    ).toBe('')
  })
})
