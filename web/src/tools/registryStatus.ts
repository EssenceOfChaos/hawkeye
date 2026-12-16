/**
 * Registry status codes (RFC 5731 and 3915, in the spelling RDAP uses) in plain words, and how worrying each is. "client" codes are set by the
 * registrar, "server" codes by the registry itself.
 */
export const REGISTRY_STATUS: Record<string, { text: string; tone?: 'warn' | 'down' }> = {
  'active': { text: 'Active, with no restrictions.' },
  'ok': { text: 'Active, with no restrictions.' },
  'client transfer prohibited': { text: 'Transfer lock: the domain cannot be moved to another registrar until the owner unlocks it. A common protection.' },
  'server transfer prohibited': { text: 'The registry has locked transfers to another registrar.' },
  'client update prohibited': { text: 'Update lock: the domain’s details cannot be changed until the owner unlocks it.' },
  'server update prohibited': { text: 'The registry has locked changes to the domain’s details.' },
  'client delete prohibited': { text: 'Delete lock: the domain cannot be deleted by mistake.' },
  'server delete prohibited': { text: 'The registry has locked the domain against deletion.' },
  'client renew prohibited': { text: 'The registrar is not allowing renewals right now.', tone: 'warn' },
  'server renew prohibited': { text: 'The registry is not allowing renewals right now.', tone: 'warn' },
  'client hold': { text: 'On hold by the registrar: the domain does not work (it is left out of DNS). Often unpaid renewal or a verification problem.', tone: 'down' },
  'server hold': { text: 'On hold by the registry: the domain does not work (it is left out of DNS).', tone: 'down' },
  'inactive': { text: 'No name servers are set, so the domain does not work.', tone: 'warn' },
  'add period': { text: 'Registered in the last few days.' },
  'auto renew period': { text: 'Renewed automatically in the last few weeks.' },
  'renew period': { text: 'Renewed in the last few days.' },
  'transfer period': { text: 'Moved to a new registrar in the last few days.' },
  'pending transfer': { text: 'A transfer to another registrar is in progress.', tone: 'warn' },
  'pending update': { text: 'A change is being processed.' },
  'pending renew': { text: 'A renewal is being processed.' },
  'pending create': { text: 'The registration is being processed.' },
  'redemption period': { text: 'Expired and in the redemption period: it no longer works, but the owner can usually still restore it, for a fee.', tone: 'down' },
  'pending restore': { text: 'Being restored after expiring.', tone: 'warn' },
  'pending delete': { text: 'About to be deleted and released for anyone to register.', tone: 'down' },
}
