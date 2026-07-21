export type DnsRecordType = 'A' | 'AAAA' | 'CNAME' | 'MX' | 'TXT' | 'NS'

export type DnsCheckRequest = {
  domain: string
  recordType: DnsRecordType
}

export type DnsServerStatus = 'resolved' | 'notFound' | 'error'

export type DnsServerResult = {
  provider: string
  location: string
  countryCode: string
  server: string
  status: DnsServerStatus
  records?: string[]
  error?: string
  durationMs: number
}

export type DnsCheckResult = {
  domain: string
  recordType: DnsRecordType
  servers: DnsServerResult[]
  propagated: boolean
  resolvedCount: number
  totalCount: number
}
