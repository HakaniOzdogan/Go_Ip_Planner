export type DnsRecordType = 'A' | 'AAAA' | 'CNAME' | 'MX' | 'TXT' | 'NS' | 'PTR' | 'SRV' | 'SOA' | 'CAA' | 'DS' | 'DNSKEY'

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
  lat: number
  lon: number
  status: DnsServerStatus
  records?: string[]
  error?: string
  durationMs: number
}

// Used for the world map's pins, which need to render before any check has
// run (no status yet) as well as after (resolved/notFound/error).
export type DnsMapPin = Pick<DnsServerResult, 'provider' | 'location' | 'countryCode' | 'server' | 'lat' | 'lon'> & {
  status?: DnsServerStatus
}

export type DnsCheckResult = {
  domain: string
  recordType: DnsRecordType
  servers: DnsServerResult[]
  propagated: boolean
  resolvedCount: number
  totalCount: number
}
