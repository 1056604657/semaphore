import './setup';
import { expect } from 'chai';
import {
  asTarget, filterHosts, identity, matchInput, targetScope, byProvider, selectedProvider,
} from '@/lib/bcc';
import en from '@/lang/en';
import zh from '@/lang/zh_cn';
import CloudTargets from '@/components/CloudTargets.vue';
import TaskForm from '@/components/TaskForm.vue';
import TaskParams from '@/components/TaskParamsAnsibleForm.vue';

describe('BCC targets', () => {
  const a = {
    hostname: 'web-01', ip: '10.0.0.1', account: 'one', region: 'bj', id: 'a', tags: ['env=prod'],
  };
  const b = {
    hostname: 'web-02', ip: '10.0.0.2', account: 'two', region: 'gz', id: 'b',
  };
  const hosts = [a, b, { hostname: 'down', ip: '10.0.0.3', blocked: 'inactive' }];
  it('keeps cloud identity across filters, refreshes and task copies', () => {
    const ecs = { ...a, provider: 'volcengine' };
    const both = [a, ecs];
    expect(identity(a)).to.equal(identity({ ...a, provider: 'bcc' }));
    expect(asTarget(a)).not.to.have.property('provider');
    expect(asTarget(ecs).provider).to.equal('volcengine');
    expect(identity(ecs)).not.to.equal(identity(a));
    expect(selectedProvider([])).to.equal('bcc');
    expect(selectedProvider([ecs])).to.equal('volcengine');
    expect(selectedProvider(both)).to.equal('all');
    expect(byProvider(both, 'all')).to.deep.equal(both);
    expect(byProvider(both, 'bcc')).to.deep.equal([a]);
    expect(byProvider(both, 'volcengine')).to.deep.equal([ecs]);
    expect(CloudTargets.computed.stale.call({ hosts: [a], draft: both })).to.deep.equal([ecs]);
    expect(targetScope(both)).to.deep.equal({ hosts: 2, accounts: 2, regions: 2 });
    expect(TaskForm.computed.canRun.call({ cloud: true, targets: both })).to.equal(false);
  });

  it('ships matching English and Chinese strings and scope placeholders', () => {
    const keys = (locale) => Object.keys(locale).filter((k) => k.startsWith('bcc.')).sort();
    expect(keys(en)).to.include('bcc.clouds.volcengine');
    expect(keys(en)).to.deep.equal(keys(zh));
    ['hostsCount', 'accountsCount', 'regionsCount', 'sources', 'count', 'matchCount']
      .forEach((key) => {
        expect(en[`bcc.${key}`].split('|')).to.have.length(2);
        expect(zh[`bcc.${key}`]).to.contain('{n}');
      });
  });

  it('matches aliases once and reports unknown and unavailable hosts', () => {
    const result = matchInput(hosts, 'WEB-01，10.0.0.1\n10.0.0.2 down,*');
    expect(result.matched).to.deep.equal([a, b]);
    expect(result.missing).to.deep.equal(['down', '*']);
    expect(filterHosts(hosts, 'env=prod 10.0', 'one', 'bj')).to.deep.equal([a]);
    expect(filterHosts(hosts, 'web', 'two', 'bj')).to.deep.equal([]);
  });

  it('requires new confirmation when a host is replaced or disappears', () => {
    const state = { hosts: [a, b], draft: [a, b] };
    expect(CloudTargets.computed.stale.call(state)).to.deep.equal([]);
    state.hosts = [{ ...a, id: 'new' }, { ...b, ip: '10.0.0.7' }];
    expect(CloudTargets.computed.stale.call(state)).to.deep.equal([a, b]);
    expect(identity(a)).to.equal(identity(asTarget(a)));
    expect(asTarget(a)).not.to.have.property('tags');
  });

  it('keeps the exact hostnames and identities when changing other task options', () => {
    const form = { item: { params: { tags: ['system'] } }, $set: Reflect.set };
    TaskForm.methods.setTargets.call(form, [asTarget(a), asTarget(b)]);
    expect(form.item.params.tags).to.deep.equal(['system']);
    const state = { app: 'ansible', params: form.item.params, ...TaskParams.methods };
    state.$emit = (event, data) => { state.value = data; };
    state.updateValue('diff', true);
    expect(state.value.limit).to.deep.equal(['web-01', 'web-02']);
    expect(state.value.bcc_targets).to.deep.equal([asTarget(a), asTarget(b)]);
    expect(state.value.diff).to.equal(true);
  });

  it('keeps counts independent of filtering and respects template mode restrictions', () => {
    const selected = [a, b, { ...a, hostname: 'third' }];
    expect(targetScope(selected)).to.deep.equal({ hosts: 3, accounts: 2, regions: 2 });
    expect(targetScope([])).to.deep.equal({ hosts: 0, accounts: 0, regions: 0 });
    const options = TaskParams.computed.options.call({ templateParams: { hide_dry_run: true } });
    expect(options.map((option) => option.name)).to.deep.equal(['diff']);
  });

  it('only enables running when there are live targets and no save is pending', () => {
    const allowed = { cloud: true, targets: [a] };
    const canRun = (overrides) => TaskForm.computed.canRun.call({ ...allowed, ...overrides });
    expect(canRun({})).to.equal(true);
    expect(canRun({ cloud: false })).to.equal(false);
    expect(canRun({ demo: true })).to.equal(false);
    expect(canRun({ formSaving: true })).to.equal(false);
    expect(canRun({ targets: [] })).to.equal(false);
    expect(canRun({ targets: new Array(1001) })).to.equal(false);
  });
});
