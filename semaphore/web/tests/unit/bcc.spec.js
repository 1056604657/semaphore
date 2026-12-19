import './setup';
import { expect } from 'chai';
import {
  asTarget, filterHosts, identity, matchInput,
} from '@/lib/bcc';
import CloudTargets from '@/components/CloudTargets.vue';
import TaskParams from '@/components/TaskParamsAnsibleForm.vue';

describe('BCC targets', () => {
  const a = {
    hostname: 'web-01', ip: '10.0.0.1', account: 'one', region: 'bj', id: 'a', tags: ['env=prod'],
  };
  const b = {
    hostname: 'web-02', ip: '10.0.0.2', account: 'two', region: 'gz', id: 'b',
  };
  const hosts = [a, b, { hostname: 'down', ip: '10.0.0.3', blocked: 'inactive' }];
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
    const state = { app: 'ansible', params: {}, ...TaskParams.methods };
    state.$emit = (event, data) => { state.value = data; };
    state.setTargets([asTarget(a), asTarget(b)]);
    state.updateValue('diff', true);
    expect(state.value.limit).to.deep.equal(['web-01', 'web-02']);
    expect(state.value.bcc_targets).to.deep.equal([asTarget(a), asTarget(b)]);
    expect(state.value.diff).to.equal(true);
  });
});
