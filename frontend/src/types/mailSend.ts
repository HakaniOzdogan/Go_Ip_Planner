export type MailStage = 'EHLO' | 'AUTH' | 'MAIL_FROM' | 'RCPT_TO' | 'DATA'

export type StartSessionRequest = {
  host: string
  port: number
  heloName: string
}

export type AdvanceAction = 'EHLO' | 'AUTH' | 'SKIP_AUTH' | 'MAIL_FROM' | 'RCPT_TO' | 'DATA' | 'ABORT'

export type AdvanceRequest = {
  action: AdvanceAction
  username?: string
  password?: string
  from?: string
  to?: string
  subject?: string
  body?: string
}

export type MailStep = {
  command: string
  response: string
  code: number
}

export type SessionStepResult = {
  sessionId?: string
  steps: MailStep[]
  stage?: MailStage
  done: boolean
  success: boolean
  failedAt?: string
}
