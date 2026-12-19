<template>
  <v-menu offset-y :nudge-bottom="6" min-width="238" rounded="lg">
    <template v-slot:activator="{ on, attrs }">
      <v-btn v-bind="attrs" v-on="on" text class="run-provider" :disabled="disabled"
        :aria-label="$t('bcc.source') + ' · ' + label(value)" data-testid="cloud-source">
        <v-icon size="18">mdi-cloud-outline</v-icon>
        <span class="source-name">{{ label(value) }}</span>
        <v-icon size="17">mdi-chevron-down</v-icon>
      </v-btn>
    </template>
    <v-list dense class="cloud-source-options">
      <v-subheader>{{ $t('bcc.source') }}</v-subheader>
      <v-list-item v-for="id in options" :key="id" :input-value="id === value"
        :disabled="!available(id)" color="primary" :data-testid="'source-' + id"
        @click="$emit('select', id)">
        <v-list-item-title>{{ label(id) }}</v-list-item-title>
        <small v-if="!available(id)" class="ml-3">{{ $t('bcc.offline') }}</small>
        <v-icon v-else-if="id === value" small color="primary">mdi-check</v-icon>
      </v-list-item>
    </v-list>
  </v-menu>
</template>
<script>
export default {
  props: { value: String, providers: Array, disabled: Boolean },
  computed: {
    options() {
      return this.providers.length > 1 ? ['all', 'bcc', 'volcengine'] : ['bcc', 'volcengine'];
    },
  },
  methods: {
    label(id) { return this.$t(`bcc.clouds.${id}`); },
    available(id) { return id === 'all' || this.providers.includes(id); },
  },
};
</script>
