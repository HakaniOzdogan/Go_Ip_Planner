import type { ApiError } from '../types/ipCalculation'
import type { PortCheckRequest, PortCheckResult, PortScanResult } from '../types/portCheck'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ''

export class PortCheckApiError extends Error {
  code: string
  details?: Record<string, unknown>

  constructor(error: ApiError) {
    super(error.message)
    this.name = 'PortCheckApiError'
    this.code = error.code
    this.details = error.details
  }
}

export async function checkPort(input: PortCheckRequest): Promise<PortCheckResult> {
  return request('/api/v1/port-check', {
    method: 'POST',
    body: JSON.stringify(input),
  })
}

export async function scanPorts(host: string, ports?: number[]): Promise<PortScanResult> {
  return request('/api/v1/port-scan', {
    method: 'POST',
    body: JSON.stringify({ host, ports }),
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
    throw new PortCheckApiError(error)
  }

  return response.json()
}
