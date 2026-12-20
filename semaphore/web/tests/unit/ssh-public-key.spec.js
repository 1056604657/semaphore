import { expect } from 'chai';
import { shallowMount } from '@vue/test-utils';
import CopyClipboardButton from '@/components/CopyClipboardButton.vue';
import SshPublicKey from '@/components/SshPublicKey.vue';
import en from '@/lang/en';
import zh from '@/lang/zh_cn';

describe('SshPublicKey.vue', () => {
  const value = 'ssh-rsa example-public-key ansible';

  function render(lang, props = {}) {
    return shallowMount(SshPublicKey, {
      propsData: { value, ...props },
      stubs: {
        'v-btn': { template: '<button v-on="$listeners"><slot /></button>' },
        'v-spacer': true,
      },
      mocks: { $t: (key) => lang[key] },
    });
  }

  it('keeps the full public key available for copying in either display mode', async () => {
    const view = render(en);
    expect(view.find('pre').classes()).to.include('collapsed');
    expect(view.findComponent(CopyClipboardButton).props('text')).to.equal(value);
    expect(view.find('p').exists()).to.equal(false);
    await view.find('button').trigger('click');
    expect(view.find('pre').classes()).not.to.include('collapsed');
    expect(view.find('pre').text()).to.equal(value);
    expect(view.findComponent(CopyClipboardButton).props('text')).to.equal(value);
    view.destroy();
  });

  [en, zh].forEach((lang) => {
    it(`shows the onboarding hint and copy confirmation for ${lang['ops.login']}`, () => {
      const view = render(lang, { showHelp: true, initiallyOpen: true });
      expect(view.find('pre').classes()).not.to.include('collapsed');
      expect(view.find('p').text()).to.contain('bootstrap/init-ansible.sh');
      expect(view.find('p').text()).to.contain('REPLACE_WITH_ANSIBLE_PUBLIC_KEY');
      expect(view.findComponent(CopyClipboardButton).props('successMessage'))
        .to.equal(lang['ops.keyCopied']);
      view.destroy();
    });
  });
});
