import { useEffect, useRef, useState } from 'react'
import type { AgentCommand, ConfigOption, Usage } from '../../../shared/agent-events'
import type { SendAttachment } from './useZeroBot'

export type ComposerProps = {
  running: boolean
  disabledReason?: string
  notice?: string
  options: ConfigOption[]
  agentName: string
  usage: Usage | null
  commands: AgentCommand[]
  canAttachImage: boolean
  draft?: { text: string; nonce: number }
  onSend: (text: string, attachments: SendAttachment[]) => void
  onStop: () => void
  onConfig: (option: string, value: string) => void
  searchFiles?: (q: string) => Promise<{ name: string; uri: string }[]>
}

const MAX_HEIGHT = 240 // ten lines

type Suggestion = { key: string; label: string; insert: string; attach?: SendAttachment }

function readImage(file: File): Promise<SendAttachment> {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onerror = () => reject(r.error)
    r.onload = () => {
      const url = String(r.result)
      resolve({
        type: 'image',
        mimeType: file.type,
        name: file.name,
        data: url.slice(url.indexOf(',') + 1)
      })
    }
    r.readAsDataURL(file)
  })
}

function Picker(p: {
  option?: ConfigOption
  prefix?: string
  onConfig: ComposerProps['onConfig']
}): React.JSX.Element | null {
  if (!p.option || p.option.values.length === 0) return null
  return (
    <select
      className="zb-select"
      aria-label={p.option.name}
      value={p.option.currentValue}
      onChange={(e) => p.onConfig(p.option!.id, e.target.value)}
    >
      {p.option.values.map((v) => (
        <option key={v.value} value={v.value}>
          {p.prefix ? `${p.prefix} · ${v.name}` : v.name}
        </option>
      ))}
    </select>
  )
}

export function Composer(p: ComposerProps): React.JSX.Element {
  const [text, setText] = useState('')
  const [attachments, setAttachments] = useState<SendAttachment[]>([])
  const [files, setFiles] = useState<Suggestion[]>([])
  const [active, setActive] = useState(0)
  const area = useRef<HTMLTextAreaElement>(null)

  // An Edit hands the text back through `draft` (nonce >= 1, bumped per use).
  const [seen, setSeen] = useState(0)
  if (p.draft && p.draft.nonce !== seen) {
    setSeen(p.draft.nonce)
    setText(p.draft.text)
  }
  useEffect(() => {
    if (p.draft) area.current?.focus()
  }, [p.draft])

  const fit = (): void => {
    const el = area.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = `${Math.min(el.scrollHeight, MAX_HEIGHT)}px`
  }
  useEffect(fit, [text])

  const slash = /^\/(\S*)$/.exec(text)
  const at = /(?:^|\s)@(\S*)$/.exec(text)
  const commandSuggestions: Suggestion[] = slash
    ? p.commands
        .filter((c) => c.name.startsWith(slash[1]))
        .map((c) => ({
          key: c.name,
          label: `/${c.name}${c.description ? ` — ${c.description}` : ''}`,
          insert: `/${c.name} `
        }))
    : []
  const suggestions =
    commandSuggestions.length > 0 ? commandSuggestions : at && p.searchFiles ? files : []

  useEffect(() => {
    if (!at || !p.searchFiles) return
    let live = true
    void p.searchFiles(at[1]).then((r) => {
      if (live)
        setFiles(
          r.map((f) => ({
            key: f.uri,
            label: f.name,
            insert: `@${f.name} `,
            attach: { type: 'resource_link', uri: f.uri, name: f.name }
          }))
        )
    })
    return () => {
      live = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [at?.[1], !!p.searchFiles])

  const choose = (s: Suggestion): void => {
    const next = slash ? s.insert : text.replace(/@\S*$/, s.insert)
    setText(next)
    if (s.attach) setAttachments((a) => [...a, s.attach!])
    setActive(0)
    area.current?.focus()
  }

  const submit = (): void => {
    const body = text.trim()
    if (!body || p.running || p.disabledReason) return
    p.onSend(body, attachments)
    setText('')
    setAttachments([])
  }

  const onKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>): void => {
    if (e.nativeEvent.isComposing) return
    if (suggestions.length > 0) {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        setActive(
          (i) => (i + (e.key === 'ArrowDown' ? 1 : suggestions.length - 1)) % suggestions.length
        )
        return
      }
      if (e.key === 'Enter' || e.key === 'Tab') {
        e.preventDefault()
        choose(suggestions[Math.min(active, suggestions.length - 1)])
        return
      }
    }
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      submit()
    } else if (e.key === 'Escape' && p.running) {
      e.preventDefault()
      p.onStop()
    }
  }

  const onPaste = (e: React.ClipboardEvent): void => {
    if (!p.canAttachImage) return
    const image = [...e.clipboardData.files].find((f) => f.type.startsWith('image/'))
    if (!image) return
    e.preventDefault()
    void readImage(image).then((a) => setAttachments((list) => [...list, a]))
  }

  const model = p.options.find((o) => o.category === 'model')
  const mode = p.options.find((o) => o.category === 'mode')
  const pct = p.usage && p.usage.size > 0 ? Math.round((p.usage.used / p.usage.size) * 100) : null

  return (
    <div className="zb-composer">
      {suggestions.length > 0 ? (
        <div className="zb-menu" role="listbox" aria-label="Suggestions">
          {suggestions.map((s, i) => (
            <button
              key={s.key}
              type="button"
              role="option"
              aria-selected={i === active}
              className="zb-menu-item"
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => choose(s)}
            >
              {s.label}
            </button>
          ))}
        </div>
      ) : null}
      {attachments.length > 0 ? (
        <div className="zb-meta">{attachments.map((a) => a.name ?? a.type).join(', ')}</div>
      ) : null}
      <textarea
        ref={area}
        className="zb-input"
        rows={1}
        aria-label="Message"
        placeholder="Reply, or type / for commands, @ for files"
        value={text}
        disabled={p.disabledReason !== undefined}
        onChange={(e) => {
          setText(e.target.value)
          setActive(0)
        }}
        onKeyDown={onKeyDown}
        onPaste={onPaste}
      />
      <div className="zb-footer-row">
        <Picker option={model} prefix={p.agentName} onConfig={p.onConfig} />
        <Picker option={mode} onConfig={p.onConfig} />
        <span className="zb-spacer" />
        {pct !== null ? (
          <span
            className="zb-meter"
            title={`${p.usage!.used.toLocaleString()} / ${p.usage!.size.toLocaleString()} tokens${
              p.usage!.cost ? ` · ${p.usage!.cost.amount} ${p.usage!.cost.currency}` : ''
            }`}
          >
            {pct}%
          </span>
        ) : null}
        {p.running ? (
          <button type="button" className="zb-btn" onClick={p.onStop}>
            Stop
          </button>
        ) : (
          <button
            type="button"
            className="zb-btn zb-btn--primary"
            disabled={!text.trim() || p.disabledReason !== undefined}
            onClick={submit}
          >
            Send
          </button>
        )}
      </div>
      {p.disabledReason ? (
        <div className="zb-notice" role="status">
          {p.disabledReason}
        </div>
      ) : null}
      {p.notice ? (
        <div className="zb-notice" role="alert">
          {p.notice}
        </div>
      ) : null}
    </div>
  )
}
