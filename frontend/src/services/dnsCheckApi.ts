import type { ApiError } from '../types/ipCalculation'
import type { DnsCheckRequest, DnsCheckResult } from '../types/dnsCheck'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ''

export class DnsCheckApiError extends Error {
  code: string
  details?: Record<string, unknown>

  constructor(error: ApiError) {
    super(error.message)
    this.name = 'DnsCheckApiError'
    this.code = error.code
    this.details = error.details
  }
}

export async function checkDns(input: DnsCheckRequest): Promise<DnsCheckResult> {
  return request('/api/v1/dns-check', {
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
    throw new DnsCheckApiError(error)
  }

  return response.json()
}
