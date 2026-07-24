export type ReceivedMail = {
  id: string
  remoteAddr: string
  from: string
  to: string[]
  subject?: string
  raw: string
  receivedAt: string
}

export type MailReceiverLine = {
  command: string
  response: string
  code: number
}

export type LocalAddressInfo = {
  hostname: string
  addresses: string[]
}

export type MailReceiverEvent =
  | { type: 'started' }
  | { type: 'connection'; connectionId: string; remoteAddr: string }
  | { type: 'line'; connectionId: string; line: MailReceiverLine }
  | { type: 'message'; connectionId: string; mail: ReceivedMail }
  | { type: 'stopped'; message?: string }
  | { type: 'error'; code: string; message: string }
