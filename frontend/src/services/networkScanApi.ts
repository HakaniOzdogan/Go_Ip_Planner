import type { ApiError } from '../types/ipCalculation'
import type { NetworkScanRequest, NetworkScanResult, ScanEvent } from '../types/networkScan'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ''

export class NetworkScanApiError extends Error {
  code: string
  details?: Record<string, unknown>

  constructor(error: ApiError) {
    super(error.message)
    this.name = 'NetworkScanApiError'
    this.code = error.code
    this.details = error.details
  }
}

export async function scanNetwork(input: NetworkScanRequest): Promise<NetworkScanResult> {
  return request('/api/v1/network-scan', {
    method: 'POST',
    body: JSON.stringify(input),
  })
}

export type NetworkScanStreamHandlers = {
  onHost?: (event: Extract<ScanEvent, { type: 'host' }>) => void
  onUpdate?: (event: Extract<ScanEvent, { type: 'update' }>) => void
  onDone?: (result: NetworkScanResult) => void
  onError?: (message: string) => void
}

// streamNetworkScan uses EventSource (Server-Sent Events) instead of fetch,
// since the browser keeps the connection open and delivers each message as
// it arrives — the fetch-based `request` helper above only resolves once
// the whole response body is complete, which is exactly what we want to
// avoid here. EventSource only supports GET, so the request is sent as
// query params rather than a JSON body.
export function streamNetworkScan(input: NetworkScanRequest, handlers: NetworkScanStreamHandlers): () => void {
  const params = new URLSearchParams({ targets: input.targets })
  if (input.ports?.length) {
    params.set('ports', input.ports.join(','))
  }

  const source = new EventSource(`${API_BASE}/api/v1/network-scan/stream?${params.toString()}`)

  source.onmessage = (message) => {
    const event: ScanEvent = JSON.parse(message.data)
    if (event.type === 'host') {
      handlers.onHost?.(event)
    } else if (event.type === 'update') {
      handlers.onUpdate?.(event)
    } else if (event.type === 'done') {
      handlers.onDone?.(event.result)
      source.close()
    } else if (event.type === 'error') {
      handlers.onError?.(event.message)
      source.close()
    }
  }

  source.onerror = () => {
    handlers.onError?.('Lost connection to the scan stream.')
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
    throw new NetworkScanApiError(error)
  }

  return response.json()
}
