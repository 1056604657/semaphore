<template>
  <div>

    <ArgsPicker
      v-if="showLimit && templateParams.allow_override_limit"
      :vars="params.limit"
      @change="setLimit"
      :title="$t('limit')"
      :arg-title="$t('limit')"
      :add-arg-title="$t('addLimit')"
    />

    <ArgsPicker
      v-if="templateParams.allow_override_tags"
      :vars="params.tags"
      @change="setTags"
      :title="$t('tags')"
      :arg-title="$t('tags')"
      :add-arg-title="$t('addTag')"
    />

    <ArgsPicker
      v-if="templateParams.allow_override_skip_tags"
      :vars="params.skip_tags"
      @change="setSkipTags"
      :title="$t('skipTags')"
      :arg-title="$t('tag')"
      :add-arg-title="$t('addSkippedTag')"
    />

    <div v-if="cloud" class="run-options">
      <label v-for="opt in options" :key="opt.name" :for="opt.name" class="run-option">
        <span>
          <strong>{{ $t('bcc.' + opt.name) }}</strong>
          <code>{{ opt.flag }}</code>
          <small>{{ $t('bcc.' + opt.name + 'Help') }}</small>
        </span>
        <input type="checkbox" role="switch" :id="opt.name" :aria-checked="!!params[opt.name]"
          :checked="params[opt.name]"
          @change="updateValue(opt.name, $event.target.checked)" />
      </label>
    </div>
    <v-row no-gutters>
      <v-col v-if="templateParams.allow_debug">
        <v-checkbox
          class="mt-0"
          :input-value="params.debug"
          v-model="params.debug"
          @change="updateValue('debug', $event)"
          hide-details
        >
          <template v-slot:label>
            <div class="text-no-wrap">
              {{ $t('debug') }} <code>-{{ 'v'.repeat(params.debug_level || 4) }}</code>
            </div>
          </template>
        </v-checkbox>
        <v-slider
          :disabled="!params.debug"
          class="ml-7 mb-2"
          style="max-width: 100px;"
          v-model="params.debug_level"
          @change="updateValue('debug_level', $event)"
          step="1"
          min="1"
          max="6"
          hide-details
        ></v-slider>
      </v-col>
      <v-col v-if="!cloud && !templateParams.hide_dry_run">
        <v-checkbox
          class="mt-0"
          :input-value="params.dry_run"
          @change="updateValue('dry_run', $event)"
        >
          <template v-slot:label>
            <div class="text-no-wrap">{{ $t('dryRun') }} <code>--check</code></div>
          </template>
        </v-checkbox>
      </v-col>
      <v-col v-if="!cloud && !templateParams.hide_diff">
        <v-checkbox
          class="mt-0"
          :input-value="params.diff"
          @change="updateValue('diff', $event)"
        >
          <template v-slot:label>
            <div class="text-no-wrap">{{ $t('diff') }} <code>--diff</code></div>
          </template>
        </v-checkbox>
      </v-col>
      <v-col v-if="templateParams.allow_override_skip_galaxy_install">
        <v-checkbox
          :input-value="params.skip_galaxy_install"
          class="mt-0"
          @change="updateValue('skip_galaxy_install', $event)"
        >
          <template v-slot:label>
            <div class="text-no-wrap">{{ $t('skipGalaxyInstall') }}</div>
          </template>
        </v-checkbox>
      </v-col>
    </v-row>
  </div>
</template>

<style lang="scss">

</style>

<script>

import ArgsPicker from '@/components/ArgsPicker.vue';

const APP_PARAMS = {
  ansible: [
    'diff',
    'debug',
    'debug_level',
    'dry_run',
    'tags',
    'skip_tags',
    'limit',
    'bcc_targets',
    'skip_galaxy_install',
  ],
};

export default {
  components: { ArgsPicker },
  props: {
    cloud: Boolean,
    showLimit: { type: Boolean, default: true },
    value: Object,
    app: String,
    templateParams: Object,
  },

  watch: {
    value(val) {
      this.params = val;
    },
  },

  data() {
    return {
      params: {
        debug_level: 4,
      },
    };
  },

  computed: {
    options() {
      return [
        { name: 'dry_run', flag: '--check' },
        { name: 'diff', flag: '--diff' },
      ].filter((opt) => !this.templateParams[`hide_${opt.name}`]);
    },
  },

  created() {
    this.params = {
      ...this.value,
      debug_level: this.value.debug_level || 4,
    };
  },

  methods: {

    setSkipTags(tags) {
      this.updateValue('skip_tags', tags);
    },

    setTags(tags) {
      this.updateValue('tags', tags);
    },

    setLimit(limit) {
      this.updateValue('limit', limit);
    },

    updateValue(prop, value) {
      this.params[prop] = value;

      let input = { ...this.params, [prop]: value };

      if (APP_PARAMS[this.app]) {
        input = (APP_PARAMS[this.app] || []).reduce((res, param) => ({
          ...res,
          [param]: input[param],
        }), {});
      }

      this.$emit('input', input);
    },
  },
};
</script>
