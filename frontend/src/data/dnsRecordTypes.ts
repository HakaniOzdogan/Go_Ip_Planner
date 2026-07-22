import type { DnsRecordType } from '../types/dnsCheck'

export type DnsRecordTypeInfo = {
  type: DnsRecordType
  /** What the abbreviation stands for, e.g. "Mail Exchange" for MX. */
  expansion: string
  /** One line, shown right under the record type selector. */
  short: string
  /** Full explanation, shown in the record type reference list. */
  long: string
}

export const dnsRecordTypeOrder: DnsRecordType[] = [
  'A', 'AAAA', 'CNAME', 'MX', 'NS', 'PTR', 'SRV', 'SOA', 'TXT', 'CAA', 'DS', 'DNSKEY',
]

export const dnsRecordTypeInfo: Record<DnsRecordType, DnsRecordTypeInfo> = {
  A: {
    type: 'A',
    expansion: 'Address',
    short: 'Contains the IPv4 address info of the hostname.',
    long: 'Maps a hostname directly to a 32-bit IPv4 address. This is the most common record type and the first thing most resolvers try, unless a CNAME redirects the lookup elsewhere.',
  },
  AAAA: {
    type: 'AAAA',
    expansion: 'IPv6 Address (Quad-A)',
    short: 'Contains the IPv6 address info of the hostname.',
    long: 'The IPv6 counterpart to A — maps a hostname to a 128-bit IPv6 address. Dual-stack sites publish both an A and an AAAA record so clients can connect over either protocol.',
  },
  CNAME: {
    type: 'CNAME',
    expansion: 'Canonical Name',
    short: 'Also known as alias record. Points the sub-domain to its domain, like pointing www.example.com to example.com.',
    long: 'A CNAME does not hold an address itself — it points one name at another, so the target’s own records apply instead. Per RFC 1034, a name with a CNAME cannot have any other record type at that same label.',
  },
  MX: {
    type: 'MX',
    expansion: 'Mail Exchange',
    short: "Contains the info where the domain's email should be routed to and mail servers' priority.",
    long: 'Tells other mail servers which host(s) accept email for the domain and in what order to try them — lower Preference numbers are tried first. Domains typically list several MX records as primary and backup exchangers.',
  },
  NS: {
    type: 'NS',
    expansion: 'Name Server',
    short: 'Contains information about the authoritative name servers of a domain.',
    long: 'Lists the name servers that are authoritative for the zone — the servers every other resolver ultimately has to ask when nothing is cached. The parent zone (e.g. the .com registry) delegates to these via its own NS records.',
  },
  PTR: {
    type: 'PTR',
    expansion: 'Pointer',
    short: 'Used in reverse IP lookup to map an IP address to a domain name — enter an IP address instead of a domain below.',
    long: 'The reverse of an A/AAAA record: given an IP address, a PTR record answers with the hostname associated with it, via the special in-addr.arpa (IPv4) or ip6.arpa (IPv6) zones. Mail servers commonly check this as a spam signal.',
  },
  SRV: {
    type: 'SRV',
    expansion: 'Service',
    short: 'Specifies the location and configuration of a particular service, allowing clients to discover and connect to it.',
    long: 'Publishes where a specific service (e.g. SIP, XMPP, a game server) can be reached — target host, port, and a priority/weight pair for load-balancing across multiple servers — instead of relying on a single fixed, well-known port.',
  },
  SOA: {
    type: 'SOA',
    expansion: 'Start of Authority',
    short: 'The start of authority is responsible for holding and specifying information about the DNS zone.',
    long: 'Every zone has exactly one Start of Authority record. It names the zone’s primary name server and administrator contact, plus the serial number and refresh/retry/expire/minimum-TTL timers that control how secondary name servers stay in sync.',
  },
  TXT: {
    type: 'TXT',
    expansion: 'Text',
    short: 'Is commonly used for other DNS records configurations like SPF, DKIM, or DMARC records.',
    long: 'Holds arbitrary text attached to a name. Originally free-form, it is now mostly used for machine-readable configuration — SPF (which servers may send mail for this domain), DKIM public keys, DMARC policy, and one-off domain-ownership verification strings.',
  },
  CAA: {
    type: 'CAA',
    expansion: 'Certification Authority Authorization',
    short: 'Used to assist in SSL validation by highlighting which authorities can issue certificates for a domain.',
    long: 'Certification Authority Authorization lets a domain owner restrict which certificate authorities are permitted to issue TLS certificates for it. CAs are required by the CA/Browser Forum baseline requirements to check this record before issuing.',
  },
  DS: {
    type: 'DS',
    expansion: 'Delegation Signer',
    short: 'Acts as a delegation signer, maintaining a chain of trust between the parent zone and child zone.',
    long: 'Delegation Signer — published in the parent zone, it holds a cryptographic hash of a DNSKEY record from the child zone. This is what lets a resolver walk the chain of trust from the root down to a signed zone during DNSSEC validation.',
  },
  DNSKEY: {
    type: 'DNSKEY',
    expansion: 'DNS Public Key',
    short: 'Contains the public signing keys like Zone Signing Key (ZSK) and Key Signing Key (KSK).',
    long: 'Holds the public keys used to verify DNSSEC signatures for the zone — typically a Zone Signing Key (ZSK) for day-to-day record signing, and a Key Signing Key (KSK) that signs the ZSK itself and is referenced by the parent zone’s DS record.',
  },
}
