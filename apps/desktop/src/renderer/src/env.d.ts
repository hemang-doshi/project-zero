/// <reference types="vite/client" />

import type { ModelUpdate } from '../../main/cockpit-model'
import type { OpName } from '../../shared/ipc'
import type { AgentPush } from '../../main/agents-client'

export type { AgentPush }

export type BridgePush = {
  harness: string
  event: { method: string; id?: unknown; params?: unknown }
}

export type MenuCommand =
  'view:zerobot' | 'view:desktop' | 'new-thread' | 'toggle-inspector' | 'toggle-sidebar' | 'palette'

declare global {
  interface Window {
    zero: {
      invoke: (op: OpName, payload?: unknown) => Promise<unknown>
      subscribe(channel: 'cockpit', cb: (u: ModelUpdate) => void): () => void
      subscribe(channel: 'bridge', cb: (u: BridgePush) => void): () => void
      subscribe(channel: 'agents', cb: (u: AgentPush) => void): () => void
      subscribe(channel: 'menu', cb: (u: MenuCommand) => void): () => void
    }
  }
}
