export type WhoisRequest = {
  domain: string
}

export type WhoisResult = {
  domain: string
  queriedServers: string[]
  registrar?: string
  registrarUrl?: string
  creationDate?: string
  updatedDate?: string
  expiryDate?: string
  registrantOrg?: string
  registrantCountry?: string
  nameServers?: string[]
  statuses?: string[]
  dnssec?: string
  raw: string
}
