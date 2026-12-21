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

describe('Manual Rocky actions', () => {
  it('lets a disabled step run once without changing the saved timer', () => {
    const plan = { timers: [{ enabled: false }] };
    let submitted = '';
    const vm = { plan, locked: false, run() { submitted = this.action; } };
    RockyDaily.methods.choose.call(vm, 'feed');
    expect(submitted).to.equal('feed');
    expect(plan.timers[0].enabled).to.equal(false);
  });

  it('asks for confirmation before single and combined SSH runs', () => {
    ['inspection', 'all'].forEach((action) => {
      const vm = { plan: { templates: [1, 2] }, templates: [{ value: 2 }] };
      RockyDaily.methods.choose.call(vm, action);
      expect(vm.confirm).to.equal(true);
      expect(vm.selected).to.deep.equal([2]);
      expect(vm.plan.templates).to.deep.equal([1, 2]);
    });
  });

  it('blocks duplicates while pending and shows the latest trigger', () => {
    const plan = {
      steps: [{ started: 1, status: 'success' }],
      manual: { requested: 2, steps: [{ status: 'pending' }] },
    };
    expect(RockyDaily.computed.active.call({ plan })).to.equal(true);
    expect(RockyDaily.computed.latest.call({ plan })[0].manual).to.equal(true);
    plan.manual.steps[0].status = 'failed';
    plan.steps[0].started = 3;
    expect(RockyDaily.computed.active.call({ plan })).to.equal(false);
    expect(RockyDaily.computed.latest.call({ plan })[0].status).to.equal('success');
  });
});
