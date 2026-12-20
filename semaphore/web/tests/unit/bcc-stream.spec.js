import './setup';
import { expect } from 'chai';
import { createPreviewCache, mergeSources, readSources } from '@/lib/bccStream';

function chunks(lines) {
  const bytes = new TextEncoder().encode(lines.map((line) => JSON.stringify(line)).join('\n'));
  let index = 0;
  return {
    async read() {
      if (index === bytes.length) return { done: true };
      index += 1;
      return { value: bytes.slice(index - 1, index) };
    },
  };
}

describe('Progressive BCC discovery', () => {
  const header = { total: 2, revision: 'first' };
  const host = { hostname: 'web-1', ip: '10.1.1.2' };
  const one = { index: 0, account: '示例', hosts: [host] };
  const two = {
    index: 1, account: 'other', failed: true, hosts: [host],
  };
  const done = { done: true };

  it('decodes fragmented Unicode and suppresses partial hosts on failure', async () => {
    const batches = [];
    await readSources(
      chunks([header, one, two, done]),
      null,
      () => {},
      (b) => batches.push(b),
    );
    expect(batches[0].account).to.equal(one.account);
    expect(batches[1].hosts).to.deep.equal([]);
    expect(mergeSources(batches)).to.have.length(1);
  });

  it('rejects incomplete, duplicated, wrong-scope and stale retry results', async () => {
    const cases = [
      [[header, one]], [[header, one, done]], [[header, one, one, done]],
      [[header, one, done], { index: 1, revision: 'first' }],
      [[header, two, done], { index: 1, revision: 'old' }],
    ];
    await Promise.all(cases.map(async ([lines, retry]) => {
      let failed = false;
      try {
        await readSources(chunks(lines), retry, () => {}, () => {});
      } catch (e) {
        failed = true;
      }
      expect(failed).to.equal(true);
    }));
    const retried = [];
    await readSources(
      chunks([header, two, done]),
      { index: 1, revision: 'first' },
      () => {},
      (b) => retried.push(b.index),
    );
    expect(retried).to.deep.equal([1]);
  });

  it('caches successful sources for 60s only within the authorized revision', () => {
    const cache = createPreviewCache();
    cache.write('first', [{ ...one, loaded: 100 }, { ...two, loaded: 100 }]);
    expect(cache.read('other', 200)).to.deep.equal([]);
    expect(cache.read('first', 60099)).to.have.length(1);
    expect(mergeSources(cache.read('first', 200))[0].pending).to.equal(true);
    expect(cache.read('first', 60100)).to.deep.equal([]);
  });

  it('blocks cross-source conflicts and clears them after retry without mutating hosts', () => {
    const batches = [one, { hosts: [{ hostname: 'WEB-1', ip: '10.1.1.3' }] }];
    expect(mergeSources(batches).map((h) => h.blocked)).to.deep.equal(['duplicate', 'duplicate']);
    expect(mergeSources([one])[0].blocked).to.equal(undefined);
    expect(host).not.to.have.property('pending');
  });
});
