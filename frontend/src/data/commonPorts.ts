export type PortCategory = 'Web' | 'Email' | 'File Sharing' | 'Remote Access' | 'Database' | 'Other'

export type CommonPort = {
  port: number
  abbr: string
  name: string
  desc: string
  category: PortCategory
}

export const commonPorts: CommonPort[] = [
  { port: 80, abbr: 'HTTP', name: 'HyperText Transfer Protocol', desc: 'Unencrypted web traffic.', category: 'Web' },
  { port: 443, abbr: 'HTTPS', name: 'HTTP Secure', desc: 'Encrypted web traffic (TLS).', category: 'Web' },
  { port: 8080, abbr: 'HTTP-alt', name: 'HTTP Alternate', desc: 'Common proxy or dev-server port.', category: 'Web' },

  { port: 25, abbr: 'SMTP', name: 'Simple Mail Transfer Protocol', desc: 'Sends email between mail servers.', category: 'Email' },
  { port: 110, abbr: 'POP3', name: 'Post Office Protocol v3', desc: 'Downloads email to a local client.', category: 'Email' },
  { port: 143, abbr: 'IMAP', name: 'Internet Message Access Protocol', desc: 'Syncs email state across devices.', category: 'Email' },
  { port: 587, abbr: 'SMTP', name: 'SMTP Submission', desc: 'Authenticated mail submission from clients.', category: 'Email' },
  { port: 993, abbr: 'IMAPS', name: 'IMAP over SSL/TLS', desc: 'Encrypted version of IMAP.', category: 'Email' },
  { port: 995, abbr: 'POP3S', name: 'POP3 over SSL/TLS', desc: 'Encrypted version of POP3.', category: 'Email' },

  { port: 21, abbr: 'FTP', name: 'File Transfer Protocol', desc: 'Transfers files between a client and a server.', category: 'File Sharing' },
  { port: 445, abbr: 'SMB', name: 'Server Message Block', desc: 'Windows file and printer sharing.', category: 'File Sharing' },

  { port: 22, abbr: 'SSH', name: 'Secure Shell', desc: 'Encrypted remote shell access and file transfer.', category: 'Remote Access' },
  { port: 23, abbr: 'Telnet', name: 'Teletype Network', desc: 'Unencrypted remote terminal access (legacy).', category: 'Remote Access' },
  { port: 1723, abbr: 'PPTP', name: 'Point-to-Point Tunneling Protocol', desc: 'Legacy VPN tunneling protocol.', category: 'Remote Access' },
  { port: 3389, abbr: 'RDP', name: 'Remote Desktop Protocol', desc: 'Windows remote desktop access.', category: 'Remote Access' },
  { port: 5900, abbr: 'VNC', name: 'Virtual Network Computing', desc: 'Remote desktop screen sharing.', category: 'Remote Access' },

  { port: 1433, abbr: 'MSSQL', name: 'Microsoft SQL Server', desc: 'Database connections for MSSQL.', category: 'Database' },
  { port: 3306, abbr: 'MySQL', name: 'MySQL Database', desc: 'Database connections for MySQL/MariaDB.', category: 'Database' },
  { port: 5432, abbr: 'PostgreSQL', name: 'PostgreSQL Database', desc: 'Database connections for PostgreSQL.', category: 'Database' },

  { port: 53, abbr: 'DNS', name: 'Domain Name System', desc: 'Resolves domain names into IP addresses.', category: 'Other' },
  { port: 194, abbr: 'IRC', name: 'Internet Relay Chat', desc: 'Real-time group chat protocol.', category: 'Other' },
  { port: 25565, abbr: 'Minecraft', name: 'Minecraft Game Server', desc: 'Default port for a Minecraft server.', category: 'Other' },
]

export const portCategoryOrder: PortCategory[] = [
  'Web',
  'Email',
  'File Sharing',
  'Remote Access',
  'Database',
  'Other',
]
