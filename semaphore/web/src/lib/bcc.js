export function identity(host) {
  return JSON.stringify([host.account, host.region, host.id, host.hostname, host.ip]);
}

export function asTarget({
  account, region, id, hostname, ip,
}) {
  return {
    account, region, id, hostname, ip,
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
    accounts: new Set(targets.map((h) => h.account)).size,
    regions: new Set(targets.map((h) => h.region)).size,
  };
}
