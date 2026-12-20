<template>
  <div class="ssh-public mb-4">
    <div class="d-flex align-center">
      <strong>{{ $t('credentialPublicKey') }}</strong>
      <v-spacer />
      <v-btn small text color="primary" :aria-expanded="String(expanded)"
        @click="expanded = !expanded">
        {{ expanded ? $t('hide') : $t('credentialShow') }}
      </v-btn>
      <CopyClipboardButton :text="value" :success-message="$t('ops.keyCopied')"
        :title="$t('ops.copyKey')" color="primary" />
    </div>
    <pre :class="{ collapsed: !expanded }">{{ value }}</pre>
    <p v-if="showHelp">{{ $t('ops.keyHelp') }}</p>
  </div>
</template>

<script>
import CopyClipboardButton from '@/components/CopyClipboardButton.vue';

export default {
  components: { CopyClipboardButton },
  props: {
    value: { type: String, required: true },
    initiallyOpen: Boolean,
    showHelp: Boolean,
  },
  data() {
    return { expanded: this.initiallyOpen };
  },
};
</script>

<style scoped>
.ssh-public {
  border-radius: 10px;
  padding: 10px 16px 16px;
  border: 1px solid var(--ops-edge);
  background: var(--ops-canvas);
  color: var(--ops-ink);
}
.ssh-public pre {
  font: 13px/1.65 ui-monospace, monospace;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: all;
}
.ssh-public pre.collapsed { white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.ssh-public p {
  border-top: 1px solid var(--ops-edge);
  margin: 12px 0 0;
  padding-top: 12px;
  color: var(--ops-muted);
  overflow-wrap: anywhere;
}
</style>
