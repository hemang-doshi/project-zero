import { isValidElement, type ReactNode } from 'react'
import Markdown, { type Components } from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { copyText } from './copy'

const textOf = (node: ReactNode): string =>
  typeof node === 'string'
    ? node
    : Array.isArray(node)
      ? node.map(textOf).join('')
      : isValidElement<{ children?: ReactNode }>(node)
        ? textOf(node.props.children)
        : ''

// Agent text is untrusted: raw HTML is dropped, only http(s) links are live,
// and images never load (the renderer CSP would block them anyway).
const components: Components = {
  a: ({ href, children }) =>
    href && /^https?:\/\//i.test(href) ? (
      <a href={href} target="_blank" rel="noreferrer noopener">
        {children}
      </a>
    ) : (
      <span>{children}</span>
    ),
  img: ({ alt }) => <span>{alt ?? ''}</span>,
  pre: ({ children }) => {
    const code = textOf(children).replace(/\n$/, '')
    return (
      <div className="zb-code">
        <pre>{children}</pre>
        <button type="button" className="zb-btn zb-btn--ghost" onClick={() => copyText(code)}>
          Copy
        </button>
      </div>
    )
  }
}

export function AgentMessage(p: {
  text: string
  meta?: string
  canRetry: boolean
  onRetry: () => void
}): React.JSX.Element {
  return (
    <div className="zb-turn">
      {p.meta ? <div className="zb-meta">{p.meta}</div> : null}
      <div className="zb-agent">
        <Markdown remarkPlugins={[remarkGfm]} skipHtml components={components}>
          {p.text}
        </Markdown>
      </div>
      <div className="zb-hover-actions">
        <button type="button" className="zb-btn zb-btn--ghost" onClick={() => copyText(p.text)}>
          Copy message
        </button>
        {p.canRetry ? (
          <button type="button" className="zb-btn zb-btn--ghost" onClick={p.onRetry}>
            Retry
          </button>
        ) : null}
      </div>
    </div>
  )
}
