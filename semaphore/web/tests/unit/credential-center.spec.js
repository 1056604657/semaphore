import './setup';
import { expect } from 'chai';
import { mount } from '@vue/test-utils';
import Vuetify from 'vuetify';
import i18n from '@/plugins/i18';
import Keys from '@/views/project/Keys.vue';
import { rotationStatus } from '@/lib/credentialRotation';
import mockAxios from './helpers/axiosMock';

describe('Credential center', () => {
  it('uses inclusive local calendar dates and leaves legacy keys unscheduled', () => {
    const today = '2028-02-16';
    const state = (date) => rotationStatus({ type: 'ssh', rotate_on: date }, today);
    expect(state()).to.equal('unscheduled');
    expect(state('2028-02-15')).to.equal('overdue');
    expect(state(today)).to.equal('dueSoon');
    expect(state('2028-03-01')).to.equal('dueSoon');
    expect(state('2028-03-02')).to.equal('scheduled');
    expect(rotationStatus({ type: 'none' }, today)).to.equal('notApplicable');
  });

  it('respects per-key lead times, including zero and cleared plans', () => {
    const key = { type: 'ssh', rotate_on: '2028-03-01', remind_days: 0 };
    expect(rotationStatus(key, '2028-02-29')).to.equal('scheduled');
    expect(rotationStatus(key, '2028-03-01')).to.equal('dueSoon');
    expect(rotationStatus(key, '2028-03-02')).to.equal('overdue');
    key.remind_days = 30;
    expect(rotationStatus(key, '2028-01-31')).to.equal('dueSoon');
    expect(rotationStatus(key, '2028-01-30')).to.equal('scheduled');
    key.rotate_on = '';
    expect(rotationStatus(key, '2028-04-01')).to.equal('unscheduled');
  });

  it('combines search and filters without rendering secrets or unauthorized actions', async () => {
    const http = mockAxios();
    http.respond(() => [
      {
        id: 1,
        type: 'string',
        name: 'Cloud',
        purpose: 'BCC',
        custodian: 'Ops',
        string: 'never-render-this',
        rotate_on: '2020-01-01',
      },
      { id: 2, type: 'ssh', name: 'Legacy' },
    ]);
    const wrapper = mount(Keys, {
      vuetify: new Vuetify(),
      i18n,
      propsData: { projectId: 9, userPermissions: 0 },
    });
    try {
      await new Promise((resolve) => { setTimeout(resolve, 0); });
      expect(wrapper.vm.filteredKeys.length).to.equal(2);
      expect(wrapper.text()).not.to.contain('never-render-this');
      expect(wrapper.find('.mdi-pencil-outline').exists()).to.equal(false);
      expect(wrapper.find('.mdi-trash-can-outline').exists()).to.equal(false);
      await wrapper.setData({ search: 'ops', status: 'overdue', keyType: 'string' });
      expect(wrapper.vm.filteredKeys.map((key) => key.id)).to.deep.equal([1]);
      await wrapper.setData({ search: 'bcc' });
      expect(wrapper.vm.filteredKeys.length).to.equal(1);
      await wrapper.setData({ search: 'never-render-this' });
      expect(wrapper.vm.filteredKeys).to.have.length(0);
      wrapper.vm.resetFilters();
      expect(wrapper.vm.filteredKeys.length).to.equal(2);
    } finally {
      wrapper.destroy();
      http.restore();
    }
  });
});
