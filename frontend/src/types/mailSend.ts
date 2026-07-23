export type MailSendRequest = {
  host: string
  port: number
  heloName: string
  from: string
  to: string
  subject: string
  body: string
  username?: string
  password?: string
}

export type MailStep = {
  command: string
  response: string
  code: number
}

export type MailSendResult = {
  host: string
  port: number
  steps: MailStep[]
  success: boolean
  failedAt?: string
}
