import type { IDSAlert, IDSEvent, IDSStats } from '../types/ids'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ''

export type IDSStreamHandlers = {
  onStarted?: () => void
  onAlert?: (alert: IDSAlert) => void
  onStats?: (stats: IDSStats) => void
  onStopped?: (message?: string) => void
  onError?: (message: string) => void
}

// streamIDS is the same EventSource-based pattern as packetCaptureApi.ts's
// streamCapture — connecting opens an independent capture handle on the
// backend for detection analysis, closing the returned cleanup function
// stops it.
export function streamIDS(interfaceName: string, handlers: IDSStreamHandlers): () => void {
  const params = new URLSearchParams({ interface: interfaceName })
  const source = new EventSource(`${API_BASE}/api/v1/ids/stream?${params.toString()}`)

  source.onmessage = (message) => {
    const event: IDSEvent = JSON.parse(message.data)
    if (event.type === 'started') {
      handlers.onStarted?.()
    } else if (event.type === 'alert') {
      handlers.onAlert?.(event.alert)
    } else if (event.type === 'stats') {
      handlers.onStats?.(event.stats)
    } else if (event.type === 'stopped') {
      handlers.onStopped?.(event.message)
      source.close()
    } else if (event.type === 'error') {
      handlers.onError?.(event.message)
      source.close()
    }
  }

  source.onerror = () => {
    handlers.onError?.('Lost connection to the IDS stream.')
    source.close()
  }

  return () => source.close()
}
