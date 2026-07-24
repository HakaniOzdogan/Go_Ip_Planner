import type { ApiError } from '../types/ipCalculation'
import type { FirewallRuleStatus } from '../types/firewall'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ''

export class FirewallApiError extends Error {
  code: string
  details?: Record<string, unknown>

  constructor(error: ApiError) {
    super(error.message)
    this.name = 'FirewallApiError'
    this.code = error.code
    this.details = error.details
  }
}

export async function openPort(port: number): Promise<FirewallRuleStatus> {
  return request('/api/v1/firewall/open', {
    method: 'POST',
    body: JSON.stringify({ port }),
  })
}

export async function closePort(port: number): Promise<FirewallRuleStatus> {
  return request('/api/v1/firewall/close', {
    method: 'POST',
    body: JSON.stringify({ port }),
  })
}

export async function getFirewallStatus(port: number): Promise<FirewallRuleStatus> {
  return request(`/api/v1/firewall/status?port=${encodeURIComponent(String(port))}`)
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
    throw new FirewallApiError(error)
  }

  return response.json()
}
