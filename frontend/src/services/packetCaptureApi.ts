import type { ApiError } from '../types/ipCalculation'
import type {
  ActivityEvent,
  CaptureEvent,
  InterfaceActivity,
  NetworkInterfaceInfo,
  PacketCaptureRequest,
} from '../types/packetCapture'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ''

export class PacketCaptureApiError extends Error {
  code: string
  details?: Record<string, unknown>

  constructor(error: ApiError) {
    super(error.message)
    this.name = 'PacketCaptureApiError'
    this.code = error.code
    this.details = error.details
  }
}

export async function listInterfaces(): Promise<NetworkInterfaceInfo[]> {
  return request('/api/v1/packet-capture/interfaces')
}

export type CaptureStreamHandlers = {
  onStarted?: () => void
  onPacket?: (event: Extract<CaptureEvent, { type: 'packet' }>) => void
  onStopped?: (message?: string) => void
  onError?: (message: string) => void
}

// streamCapture is the same EventSource-based pattern as
// networkScanApi.ts's streamNetworkScan — a live capture is unbounded (no
// final aggregated result), so it only ever ends via "stopped" or "error".
export function streamCapture(input: PacketCaptureRequest, handlers: CaptureStreamHandlers): () => void {
  const params = new URLSearchParams({ interface: input.interface })
  if (input.filter?.trim()) {
    params.set('filter', input.filter.trim())
  }

  const source = new EventSource(`${API_BASE}/api/v1/packet-capture/stream?${params.toString()}`)

  source.onmessage = (message) => {
    const event: CaptureEvent = JSON.parse(message.data)
    if (event.type === 'started') {
      handlers.onStarted?.()
    } else if (event.type === 'packet') {
      handlers.onPacket?.(event)
    } else if (event.type === 'stopped') {
      handlers.onStopped?.(event.message)
      source.close()
    } else if (event.type === 'error') {
      handlers.onError?.(event.message)
      source.close()
    }
  }

  source.onerror = () => {
    handlers.onError?.('Lost connection to the capture stream.')
    source.close()
  }

  return () => source.close()
}

export type ActivityStreamHandlers = {
  onActivity?: (activities: InterfaceActivity[]) => void
  onStopped?: (message?: string) => void
  onError?: (message: string) => void
}

// streamActivity is the same EventSource pattern as streamCapture, but it
// runs continuously in the background before any real capture has started —
// it's only ever used to animate the interface list's live/idle indicators.
export function streamActivity(handlers: ActivityStreamHandlers): () => void {
  const source = new EventSource(`${API_BASE}/api/v1/packet-capture/activity`)

  source.onmessage = (message) => {
    const event: ActivityEvent = JSON.parse(message.data)
    if (event.type === 'activity') {
      handlers.onActivity?.(event.activities)
    } else if (event.type === 'stopped') {
      handlers.onStopped?.(event.message)
      source.close()
    } else if (event.type === 'error') {
      handlers.onError?.(event.message)
      source.close()
    }
  }

  source.onerror = () => {
    handlers.onError?.('Lost connection to the activity stream.')
    source.close()
  }

  return () => source.close()
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...init.headers,
    },
  })

  if (!response.ok) {
    const payload = await response.json().catch(() => null)
    const error: ApiError = payload?.error ?? {
      code: 'REQUEST_FAILED',
      message: `Request failed with status ${response.status}`,
    }
    throw new PacketCaptureApiError(error)
  }

  return response.json()
}
