import './setup';
import { expect } from 'chai';
import { logMatches, recap, withoutSetupNoise } from '@/lib/runLog';
import Results from '@/components/ScriptResults.vue';
import en from '@/lang/en';
import zh from '@/lang/zh_cn';

describe('playbook log filters', () => {
  const logs = [
    { output: 'fatal: [db-02]: FAILED!' },
    { output: 'PLAY RECAP ********' },
    { output: 'db-01 : ok=10 changed=2 unreachable=0 failed=0' },
    { output: '\u001b[31mdb-02 : ok=0 changed=0 unreachable=0 failed=1\u001b[0m' },
  ];
  it('extracts the recap, strips ANSI and puts failed hosts first', () => {
    expect(recap(logs).map((h) => h.name)).to.deep.equal(['db-02', 'db-01']);
    expect(recap(logs.slice(2))).to.deep.equal([]);
    expect(logMatches(logs, 'DB-02', true)).to.deep.equal([logs[0], logs[3]]);
    expect(logMatches(logs, '', false)).to.equal(logs);
  });
  it('omits only known skip messages and preserves setup errors', () => {
    const skipped = { output: 'No roles/requirements.yml file found. Skip Galaxy install process.' };
    const failure = { output: 'ERROR: requirements.yml missing' };
    expect(withoutSetupNoise([skipped, failure])).to.deep.equal([failure]);
  });
  it('never groups truncated, missing or nonmatching results', () => {
    const entries = [1, 2, 3, 4, 5].map((index) => ({
      host: { hostname: `web-${index}` },
      index,
      status: 'ok',
      finished: 1,
      code: index === 5 ? 1 : 0,
      stdout: 'same',
      truncated: index === 3,
    }));
    entries[3].finished = null;
    const groups = Results.computed.rows.call({ entries, filter: 'all', group: true });
    expect(groups.map((g) => g.members.length)).to.deep.equal([2, 1, 1, 1]);
    expect(Object.keys(en).filter((k) => k.startsWith('batch.')))
      .to.deep.equal(Object.keys(zh).filter((k) => k.startsWith('batch.')));
  });
});
