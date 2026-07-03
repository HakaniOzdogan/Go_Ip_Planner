import type {
  ApiError,
  CalculateRequest,
  CalculationResponse,
  ComparePlanInput,
  ComparePlansResponse,
  HistoryListResponse,
  HostSuggestion,
} from '../types/ipCalculation'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ''

export class IpCalculationApiError extends Error {
  code: string
  details?: Record<string, unknown>

  constructor(error: ApiError) {
    super(error.message)
    this.name = 'IpCalculationApiError'
    this.code = error.code
    this.details = error.details
  }
}

export async function calculateIp(input: CalculateRequest): Promise<CalculationResponse> {
  return request('/api/v1/ip-calculations', {
    method: 'POST',
    body: JSON.stringify(input),
  })
}

export async function listCalculations(): Promise<HistoryListResponse> {
  return request('/api/v1/ip-calculations?limit=12&offset=0')
}

export async function getCalculation(id: string): Promise<CalculationResponse> {
  return request(`/api/v1/ip-calculations/${encodeURIComponent(id)}`)
}

export async function setFavorite(id: string, favorite: boolean, note = ''): Promise<void> {
  await request(`/api/v1/ip-calculations/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: JSON.stringify({ favorite, note }),
  })
}

export async function suggestPlan(requiredHosts: number, baseNetwork: string): Promise<HostSuggestion> {
  return request('/api/v1/ip-plans/suggest', {
    method: 'POST',
    body: JSON.stringify({ requiredHosts, baseNetwork }),
  })
}

export async function comparePlans(plans: ComparePlanInput[]): Promise<ComparePlansResponse> {
  return request('/api/v1/ip-plans/compare', {
    method: 'POST',
    body: JSON.stringify({ plans }),
  })
}

export function exportUrl(id: string, format: 'json' | 'csv' | 'txt') {
  return `${API_BASE}/api/v1/ip-calculations/${encodeURIComponent(id)}/export?format=${format}`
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
    throw new IpCalculationApiError(error)
  }

  if (response.status === 204) {
    return undefined as T
  }

  return response.json()
}
