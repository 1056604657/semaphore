import './setup';
import { expect } from 'chai';
import TargetPicker from '@/components/TargetPicker.vue';
import mockAxios from './helpers/axiosMock';

describe('TargetPicker', () => {
  const hosts = [
    {
      id: 'web', name: 'frontend', ip: '192.0.2.1', vpc: 'east', tags: ['prod'],
    },
    {
      id: 'db', name: 'database', ip: '192.0.2.2', vpc: 'west', tags: ['test'],
    },
  ];

  it('combines the filters without discarding earlier selections', () => {
    const ctx = {
      hosts, query: 'FRONT', vpc: 'east', tag: 'prod',
    };
    expect(TargetPicker.computed.filtered.call(ctx)).to.deep.equal([hosts[0]]);
    ctx.query = '2.2';
    expect(TargetPicker.computed.filtered.call(ctx)).to.deep.equal([]);
    ctx.vpc = 'west';
    ctx.tag = 'test';
    expect(TargetPicker.computed.filtered.call(ctx)).to.deep.equal([hosts[1]]);
  });

  it('clears the previous account and submits only explicit inventory names', async () => {
    const http = mockAxios();
    try {
      http.respond(() => hosts);
      const ctx = {
        ...TargetPicker.data(),
        group: 'account_old',
        chosen: ['web'],
        projectId: 1,
        templateId: 2,
        $emit(key, value) { this.value = value; },
      };
      await TargetPicker.methods.open.call(ctx, 'account_demo');
      expect(http.requests[0].url).to.equal('/api/project/1/templates/2/targets');
      expect(ctx.value).to.equal(null);
      expect(ctx.draft).to.deep.equal([]);
      ctx.draft = hosts;
      TargetPicker.methods.apply.call(ctx);
      expect(ctx.value).to.equal('web,db');
    } finally {
      http.restore();
    }
  });
});
