import type { ApiError } from '../types/ipCalculation'
import type { NetworkScanRequest, NetworkScanResult } from '../types/networkScan'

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
