<template>
  <v-toolbar flat tag="div" class="ops-heading">
    <v-app-bar-nav-icon @click="drawer" :aria-label="$t('ops.menu')" />
    <v-toolbar-title>
      <v-icon size="20" aria-hidden="true">{{ icon }}</v-icon>
      <h1>{{ title }}</h1>
    </v-toolbar-title>
    <v-spacer />
    <slot />
  </v-toolbar>
</template>

<script>
import EventBus from '@/event-bus';

export default {
  props: {
    icon: { type: String, required: true },
    title: { type: String, required: true },
  },
  methods: {
    drawer() { EventBus.$emit('i-show-drawer'); },
  },
};
</script>

<style lang="scss">
.ops-page {
  --ops-edge: #dfe6ef;
  --ops-ink: #192f4a;
  --ops-muted: #526680;
  --ops-accent: #205bc2;
  --ops-tint: #edf4ff;
  --ops-surface: #fff;
  --ops-canvas: #f5f7fb;
  .theme--dark & {
    --ops-edge: #38475c;
    --ops-ink: #ebf1fa;
    --ops-muted: #b5c3d6;
    --ops-accent: #a5c8ff;
    --ops-tint: #233d63;
    --ops-surface: #202c3d;
    --ops-canvas: #151e2c;
  }
  min-height: 100vh;
  background: var(--ops-canvas);
  color: var(--ops-ink);

  > main, .ops-heading .v-toolbar__content {
    max-width: 1600px;
    margin-inline: auto;
    padding-inline: 3%;
  }
  > main { padding-block: 24px; }
  .ops-heading.v-toolbar {
    border-bottom: 1px solid var(--ops-edge);
    background: var(--ops-surface);
    color: var(--ops-ink);
    .v-toolbar__title {
      display: flex;
      align-items: center;
      gap: 12px;
      padding: 0;
      min-width: 0;
      .v-icon {
        color: var(--ops-accent);
        background: var(--ops-tint);
        border-radius: 10px;
        width: 36px;
        height: 36px;
      }
    }
    h1 { font-size: 20px; font-weight: 650; white-space: normal; line-height: 1.2; }
    .v-btn--icon { color: var(--ops-muted); }
    .v-btn { flex-shrink: 0; }
  }
  .v-btn:not(.v-btn--icon):not(.v-btn--fab) {
    border-radius: 8px;
    text-transform: none;
    letter-spacing: normal;
    font-weight: 600;
    box-shadow: none;
  }
  :focus-visible:is(button, a) { outline: 2px solid var(--ops-accent); outline-offset: -2px; }
  @media (max-width: 959px) {
    > main { padding: 16px 12px; }
    .ops-heading .v-toolbar__content { padding-inline: 4px 12px; }
    .ops-heading.v-toolbar .v-toolbar__title {
      margin-left: 2px !important;
      h1 { font-size: 17px; }
      .v-icon { display: none; }
    }
    .ops-heading .v-btn:not(.v-btn--icon) { padding-inline: 9px; }
  }
}
</style>
