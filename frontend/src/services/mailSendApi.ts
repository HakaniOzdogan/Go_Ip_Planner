import type { ApiError } from '../types/ipCalculation'
import type { AdvanceRequest, SessionStepResult, StartSessionRequest } from '../types/mailSend'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ''

export class MailSendApiError extends Error {
  code: string
  details?: Record<string, unknown>

  constructor(error: ApiError) {
    super(error.message)
    this.name = 'MailSendApiError'
    this.code = error.code
    this.details = error.details
  }
}

export async function startMailSession(input: StartSessionRequest): Promise<SessionStepResult> {
  return request('/api/v1/mail-send/sessions', {
    method: 'POST',
    body: JSON.stringify(input),
  })
}

export async function advanceMailSession(sessionId: string, input: AdvanceRequest): Promise<SessionStepResult> {
  return request(`/api/v1/mail-send/sessions/${encodeURIComponent(sessionId)}/advance`, {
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
    throw new MailSendApiError(error)
  }

  return response.json()
}
