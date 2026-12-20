import { expect } from 'chai';
import en from '@/lang/en';
import zh from '@/lang/zh_cn';
import { shallowMount, createLocalVue } from '@vue/test-utils';
import TaskStatus from '@/components/TaskStatus.vue';

function vm(status, lang = en) {
  return shallowMount(TaskStatus, {
    localVue: createLocalVue(),
    propsData: { status },
    mocks: { $t: (key) => lang[key] },
  }).vm;
}

describe('TaskStatus.vue', () => {
  const tests = [
    {
      status: 'waiting', icon: 'mdi-alarm', title: 'Queued', color: '',
    },
    {
      status: 'starting', icon: 'mdi-play-circle', title: 'Starting', color: 'warning',
    },
    {
      status: 'running', icon: '', title: 'Running', color: 'primary',
    },
    {
      status: 'success', icon: 'mdi-check-circle', title: 'Success', color: 'success',
    },
    {
      status: 'error', icon: 'mdi-information', title: 'Failed', color: 'error',
    },
    {
      status: 'stopping', icon: 'mdi-stop-circle', title: 'Stopping', color: '',
    },
    {
      status: 'stopped', icon: 'mdi-stop-circle', title: 'Stopped', color: '',
    },
    {
      status: 'confirmed', icon: 'mdi-check-circle', title: 'Confirmed', color: 'warning',
    },
    {
      status: 'waiting_confirmation',
      icon: 'mdi-pause-circle',
      title: 'Awaiting confirmation',
      color: 'warning',
    },
    {
      status: 'rejected', icon: 'mdi-information', title: 'Rejected', color: 'error',
    },
  ];

  tests.forEach(({
    status, icon, title, color,
  }) => {
    it(`maps "${status}"`, () => {
      const v = vm(status);
      expect(v.getStatusIcon(status)).to.equal(icon);
      expect(v.humanizeStatus(status)).to.equal(title);
      expect(v.getStatusColor(status)).to.equal(color);
      expect(vm(status, zh).humanizeStatus(status)).to.match(/[一-龥]/);
    });
  });

  it('keeps the log readable for an unfamiliar status', () => {
    const v = vm('bogus');
    expect(v.getStatusIcon('bogus')).to.equal('mdi-help-circle-outline');
    expect(v.humanizeStatus('bogus')).to.equal('bogus');
    expect(v.getStatusColor('bogus')).to.equal('');
  });
});
