// Keep package evidence shared across CVEs until a user opens a specific row.
export function summarizeImpact(report) {
  const byCve = new Map();
  const affected = new Set();
  report.groups.forEach((group) => {
    const hosts = new Set();
    const packages = new Set();
    group.patches.forEach((patch) => {
      packages.add(patch.name);
      patch.hosts.forEach((id) => hosts.add(id));
    });
    if (!hosts.size) return;
    hosts.forEach((id) => affected.add(id));
    group.cves.forEach((id) => {
      if (!byCve.has(id)) {
        byCve.set(id, {
          id,
          severity: group.severity,
          published: 0,
          groups: [],
          hosts: new Set(),
          names: new Set(),
        });
      }
      const row = byCve.get(id);
      if (group.severity === 'critical') row.severity = 'critical';
      row.published = Math.max(group.published, row.published);
      row.groups.push(group);
      hosts.forEach((i) => row.hosts.add(i));
      packages.forEach((name) => row.names.add(name));
    });
  });
  const items = Array.from(byCve.values()).map((row) => ({
    id: row.id,
    severity: row.severity,
    published: row.published,
    groups: row.groups,
    count: row.hosts.size,
    names: Array.from(row.names).sort(),
    search: [row.id, ...row.names, ...row.groups.map((g) => g.id)].join(' ').toLowerCase(),
  })).sort((a, b) => a.severity.localeCompare(b.severity)
    || b.published - a.published || a.id.localeCompare(b.id));
  return Object.freeze({ ...report, items, affected: affected.size });
}

export function hostsForCVE(report, item) {
  const hosts = new Map();
  item.groups.forEach((group) => {
    group.patches.forEach((patch) => {
      patch.hosts.forEach((i) => {
        if (!hosts.has(i)) hosts.set(i, { ...report.rows[i], patches: [] });
        hosts.get(i).patches.push({ ...patch, advisory: group.id });
      });
    });
  });
  return Array.from(hosts.values()).sort((a, b) => a.hostname.localeCompare(b.hostname));
}
