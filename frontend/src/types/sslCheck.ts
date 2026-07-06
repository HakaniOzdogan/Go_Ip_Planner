export type SslCheckRequest = {
  host: string
  port?: number
}

export type SslCertificateInfo = {
  subject: string
  issuer: string
  notBefore: string
  notAfter: string
  daysUntilExpiry: number
  serialNumber: string
  signatureAlgorithm: string
  publicKeyAlgorithm: string
  keyBits?: number
  sans?: string[]
  isCA: boolean
}

export type SecurityWarning = {
  message: string
  reason: string
}

export type SslCheckResult = {
  host: string
  port: number
  protocol: string
  cipherSuite: string
  chain: SslCertificateInfo[]
  hostnameMatches: boolean
  chainTrusted: boolean
  chainError?: string
  isExpired: boolean
  isSelfSigned: boolean
  warnings?: SecurityWarning[]
}
