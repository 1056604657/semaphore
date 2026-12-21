import { expect } from 'chai';
import isSystemCheck from '@/lib/systemCheck';

describe('RPM collection entry points', () => {
  const rpm = {
    playbook: 'playbooks/inspection.yml',
    task_params: { allow_override_limit: true },
  };

  it('uses System Check without a survey', () => {
    expect(isSystemCheck(rpm)).to.equal(true);
    expect(isSystemCheck({ ...rpm, runner_tag: 'remote' })).to.equal(false);
    expect(isSystemCheck({ ...rpm, task_params: {} })).to.equal(false);
    expect(isSystemCheck({ ...rpm, playbook: 'other/inspection.yml' })).to.equal(false);
  });

  it('only accepts a fixed scope without CLI argument overrides', () => {
    const taskParams = { ...rpm.task_params, allow_override_inventory: true };
    expect(isSystemCheck({ ...rpm, task_params: taskParams })).to.equal(false);
    expect(isSystemCheck({ ...rpm, allow_override_args_in_task: true })).to.equal(false);
    expect(isSystemCheck({ ...rpm, playbook: 'playbooks/connectivity.yml' })).to.equal(false);
  });
});
