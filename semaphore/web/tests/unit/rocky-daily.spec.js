import { expect } from 'chai';
import RockyDaily from '@/components/RockyDaily.vue';

describe('Rocky daily schedule', () => {
  it('requires a template only for collection and orders enabled stages', () => {
    const timers = ['01:00', '02:00', '03:00', '04:00'].map((time) => ({ enabled: true, time }));
    const plan = { timers, templates: [] };
    const valid = () => RockyDaily.computed.valid.call({ plan });
    expect(valid()).to.equal(false);
    plan.templates.push(10);
    expect(valid()).to.equal(true);
    timers[2].time = '04:00';
    expect(valid()).to.equal(false);
    timers[2].enabled = false;
    plan.templates = [];
    expect(valid()).to.equal(true);
  });
});
