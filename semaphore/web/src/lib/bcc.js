// Existing tasks store BCC targets without a provider field.
export function providerOf(host) {
  return host.provider || 'bcc';
}

export function selectedProvider(hosts) {
  const providers = new Set(hosts.map(providerOf));
  if (providers.size > 1) return 'all';
  return providers.size ? providerOf(hosts[0]) : 'bcc';
}

export function byProvider(hosts, provider) {
  return provider === 'all' ? hosts : hosts.filter((h) => providerOf(h) === provider);
}

export function identity(host) {
  return JSON.stringify([
    providerOf(host), host.account, host.region, host.id, host.hostname, host.ip,
  ]);
}

export function asTarget({
  account, region, id, hostname, ip, provider,
}) {
  return {
    account, region, id, hostname, ip, ...(provider ? { provider } : {}),
  };
}

export function matchInput(hosts, input) {
  const lookup = new Map();
  hosts.filter((h) => !h.blocked).forEach((h) => {
    lookup.set(h.hostname.toLowerCase(), h);
    lookup.set(h.ip, h);
  });
  const matched = new Map();
  const missing = [];
  input.split(/[\s,，;；]+/).filter(Boolean).forEach((s) => {
    const host = lookup.get(s.toLowerCase());
    if (host) matched.set(identity(host), host);
    else missing.push(s);
  });
  return { matched: Array.from(matched.values()), missing };
}

export function filterHosts(hosts, query, account, region) {
  const keywords = (query || '').trim().toLowerCase().split(/\s+/);
  return hosts.filter((h) => (!account || account === h.account)
    && (!region || region === h.region)
    && keywords.every((keyword) => [h.hostname, h.ip, h.account, h.id, ...(h.tags || [])]
      .some((part) => part.toLowerCase().includes(keyword))));
}

export function targetScope(targets) {
  return {
    hosts: targets.length,
    accounts: new Set(targets.map((h) => JSON.stringify([providerOf(h), h.account]))).size,
    regions: new Set(targets.map((h) => JSON.stringify([providerOf(h), h.region]))).size,
  };
}
