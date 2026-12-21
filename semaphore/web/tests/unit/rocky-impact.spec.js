import { expect } from 'chai';
import { summarizeImpact, hostsForCVE } from '@/lib/rockyImpact';

describe('Rocky CVE patch candidates', () => {
  it('combines advisories and counts a host once per CVE, preserving the evidence', () => {
    const report = summarizeImpact({
      rows: [{ hostname: 'web-b' }, { hostname: 'web-a' }],
      groups: [{
        id: 'one',
        severity: 'important',
        published: 2,
        cves: ['CVE-2025-1111', 'CVE-2025-2222'],
        patches: [{ name: 'lib', hosts: [0] }, { name: 'lib-devel', hosts: [0] }],
      }, {
        id: 'two',
        severity: 'critical',
        published: 1,
        cves: ['CVE-2025-1111'],
        patches: [{ name: 'lib', hosts: [0, 1] }],
      }, {
        id: 'three', cves: ['CVE-2025-3333'], patches: [],
      }],
    });
    expect(report.items).to.have.length(2);
    expect(report.affected).to.equal(2);
    expect(report.items[0]).to.include({
      id: 'CVE-2025-1111', count: 2, severity: 'critical', published: 2,
    });
    expect(report.items[1].count).to.equal(1);
    const hosts = hostsForCVE(report, report.items[0]);
    expect(hosts.map((h) => h.hostname)).to.deep.equal(['web-a', 'web-b']);
    expect(hosts[1].patches.map((p) => p.advisory)).to.deep.equal(['one', 'one', 'two']);
  });
});
