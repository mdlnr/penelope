<script setup lang="ts">
import BackupFilters from "@/components/BackupFilters.vue";
import BackupObjectives from "@/components/BackupObjectives.vue";
import {
  type BackupDraft,
  backupFilters,
  filterSummary,
  strategyLabels,
  usesNativeSnapshots,
} from "@/helpers/backupForm";
import { sourceName } from "@/helpers/backups";
import { t } from "@/i18n";
import { type Backup, BackupStrategy, BackupType } from "@/models/api";
import { UiHelp, UiInput, UiSelect } from "@company/ui";
import { CalendarClock, ChevronDown, FolderInput, ListFilter } from "@lucide/vue";
import { computed } from "vue";

const props = defineProps<{ original?: Backup; conflict?: string }>();
const draft = defineModel<BackupDraft>({ required: true });
const pendingFilter = defineModel<boolean>("pendingFilter");
const editing = computed(() => !!props.original);
const tables = computed(() => draft.value.type === BackupType.BIG_QUERY);
const recurring = computed(() => draft.value.strategy === BackupStrategy.SNAPSHOT);
const native = computed(() => usesNativeSnapshots(draft.value));
const strategies = computed(() =>
  [BackupStrategy.SNAPSHOT, BackupStrategy.ONESHOT, BackupStrategy.MIRROR].map((value) => ({
    value,
    label: strategyLabels.value[value],
  })),
);
const strategyGuide = computed(() => {
  const bucket = draft.value.type === BackupType.CLOUD_STORAGE;
  return {
    [BackupStrategy.SNAPSHOT]: tables.value
      ? t("strategy.snapshotTables")
      : bucket
        ? t("strategy.snapshotFiles")
        : t("strategy.snapshotHelp"),
    [BackupStrategy.ONESHOT]: t("strategy.onceHelp"),
    [BackupStrategy.MIRROR]: tables.value
      ? t("strategy.mirrorTables")
      : bucket
        ? t("strategy.mirrorFiles")
        : t("strategy.mirrorHelp"),
  };
});
const strategyHint = computed(() => {
  const strategy = draft.value.strategy;
  const lock = t("strategy.lock");
  return strategy ? strategyGuide.value[strategy] + " " + lock : lock;
});
const intervalHint = computed(() => {
  const hours = draft.value.snapshot_options.frequency_in_hours;
  if (!hours || hours < 1 || !Number.isInteger(hours)) return t("schedule.example");
  if (hours === 24) return t("schedule.daily");
  if (24 % hours === 0) return t("schedule.runs", 24 / hours);
  if (hours % 24 === 0) return t("schedule.days", hours / 24);
  return t("schedule.hours", hours);
});
const intervalHelp = computed(() => {
  const rpo = draft.value.recovery_point_objective;
  const goal = rpo && rpo > 0 && Number.isInteger(rpo) ? t("schedule.goal", { hours: rpo }) : t("schedule.rpo");
  return t("schedule.help", { goal });
});
const lifetimeOptions = computed(() =>
  draft.value.strategy === BackupStrategy.MIRROR ? draft.value.mirror_options : draft.value.snapshot_options,
);
// The update API ignores empty descriptions and zero values for existing TTLs and archive delays.
const previousLifetime = computed(() =>
  props.original?.strategy === BackupStrategy.MIRROR
    ? props.original.mirror_options?.lifetime_in_days
    : props.original?.snapshot_options?.lifetime_in_days,
);
const previousArchive = computed(() => props.original?.target?.archive_ttm);
const retentionHelp = computed(() => {
  const days = lifetimeOptions.value.lifetime_in_days;
  if ((!days && previousLifetime.value) || (days != null && (days < 0 || !Number.isInteger(days))))
    return previousLifetime.value ? t("retention.positive") : t("retention.unlimited");
  const expiry = days ? t("retention.expires", days) : t("retention.noLimit");
  if (draft.value.strategy === BackupStrategy.ONESHOT) return t("retention.once", { expiry });
  if (draft.value.strategy === BackupStrategy.MIRROR) return t("retention.mirror", { expiry });
  if (native.value) return t("retention.native", { expiry });
  if (tables.value) return t("retention.table", { expiry });
  return t("retention.file", { expiry });
});
const hasFilters = computed(() => {
  const { include, exclude } = backupFilters(draft.value);
  return include?.length || exclude?.length;
});
const missesObjective = computed(() => {
  const { recovery_point_objective: rpo, snapshot_options } = draft.value;
  return recurring.value && rpo != null && rpo > 0 && (snapshot_options.frequency_in_hours ?? 0) > rpo;
});
const retentionWarning = computed(() => {
  const days = lifetimeOptions.value.lifetime_in_days;
  if (!days || days < 1) return "";
  if (editing.value) {
    if (native.value && (!previousLifetime.value || days < previousLifetime.value))
      return t("retention.existingWarning");
  } else if (draft.value.strategy === BackupStrategy.ONESHOT) {
    return t("retention.onceWarning");
  } else if (draft.value.strategy === BackupStrategy.MIRROR) {
    return t("retention.mirrorWarning");
  }
  return "";
});
</script>

<template>
  <div class="backup-fields grid gap-6 md:grid-cols-2" :class="editing ? 'edit-fields' : 'create-fields'">
    <div class="source-settings grid gap-4 content-start min-w-0">
      <section v-if="!editing" class="grid gap-3 min-w-0">
        <h3><FolderInput aria-hidden="true" /> {{ t("common.source") }}</h3>
        <slot name="source" />
        <details v-if="sourceName(draft)" :key="sourceName(draft)" class="backup-options">
          <summary>
            <ListFilter aria-hidden="true" />
            {{ tables ? t("form.tableFilters") : t("form.pathFilters") }}
            <span class="ml-auto text-xs" :class="conflict ? 'text-destructive' : 'text-muted-foreground'">
              {{ conflict ? t("form.conflicts") : filterSummary(draft) }}
            </span>
            <ChevronDown aria-hidden="true" />
          </summary>
          <div class="grid gap-3 pt-3 min-[32rem]:grid-cols-2 items-start">
            <BackupFilters v-model="draft" v-model:pending="pendingFilter" :conflict="conflict" />
          </div>
          <p v-if="hasFilters" class="mt-1 text-xs text-muted-foreground">{{ t("form.resetFilters") }}</p>
        </details>
      </section>
      <UiInput
        :label="t('common.description')"
        :placeholder="editing ? undefined : t('form.example')"
        :required="!!original?.description"
        :error="original?.description && !draft.description ? t('form.descriptionRequired') : undefined"
        v-model="draft.description"
      />
      <template v-if="editing">
        <h3 class="mt-1"><ListFilter aria-hidden="true" /> {{ tables ? t("form.tables") : t("form.paths") }}</h3>
        <BackupFilters v-model="draft" v-model:pending="pendingFilter" :conflict="conflict" />
      </template>
      <BackupObjectives v-else v-model="draft" />
    </div>
    <div
      class="timing-settings grid gap-4 content-start min-w-0 md:border-l md:border-border md:pl-6"
      :class="{ 'three-fields': recurring && !native }"
    >
      <section class="schedule grid gap-4 content-start min-w-0" :class="{ recurring }">
        <div class="schedule-heading col-span-full flex items-center justify-between flex-wrap gap-2">
          <h3><CalendarClock aria-hidden="true" /> {{ t("schedule.title") }}</h3>
          <UiHelp
            v-if="!editing"
            :label="t('strategy.compare')"
            show-label
            :description="strategies.map(({ label, value }) => label + '. ' + strategyGuide[value]).join(' ')"
          >
            <dl class="strategy-guide">
              <div v-for="option in strategies" :key="option.value">
                <dt>{{ option.label }}</dt>
                <dd>{{ strategyGuide[option.value] }}</dd>
              </div>
            </dl>
          </UiHelp>
        </div>
        <UiSelect
          v-if="!editing"
          :label="t('common.strategy')"
          required
          :options="strategies"
          :placeholder="t('strategy.choose')"
          v-model="draft.strategy"
          :hint="strategyHint"
        />
        <div v-if="draft.strategy" class="intervals grid items-start gap-3" :class="{ 'grid-cols-2': recurring }">
          <UiInput
            v-if="recurring"
            :label="t('schedule.interval')"
            type="number"
            min="1"
            required
            :hint="intervalHint"
            :help="intervalHelp"
            v-model="draft.snapshot_options.frequency_in_hours"
          />
          <UiInput
            :label="t('schedule.retention')"
            :placeholder="previousLifetime ? undefined : '0'"
            type="number"
            :min="previousLifetime ? 1 : 0"
            :required="!!previousLifetime"
            :hint="previousLifetime ? t('schedule.minimum') : t('schedule.noExpiry')"
            :help="retentionHelp"
            v-model="lifetimeOptions.lifetime_in_days"
          />
        </div>
        <p v-if="missesObjective" role="status" class="col-span-full text-warning">
          {{ t("schedule.misses", { hours: draft.recovery_point_objective }) }}
        </p>
        <p v-if="retentionWarning" role="status" class="col-span-full text-warning">{{ retentionWarning }}</p>
      </section>
      <template v-if="editing">
        <UiInput
          v-if="!native"
          :label="t('form.archive')"
          :placeholder="previousArchive ? undefined : '0'"
          type="number"
          :min="previousArchive ? 1 : 0"
          :required="!!previousArchive"
          :hint="previousArchive ? t('schedule.minimum') : t('form.noArchive')"
          v-model="draft.target.archive_ttm"
        />
        <BackupObjectives v-model="draft" />
      </template>
      <slot v-else name="destination" />
    </div>
  </div>
</template>

<style>
.strategy-guide {
  line-height: 1.4;
}
.strategy-guide > div + div {
  margin-top: 0.375rem;
  padding-top: 0.375rem;
  border-top: 1px solid rgb(255 255 255 / 22%);
}
.strategy-guide dt {
  font-weight: 650;
  color: var(--ui-light-teal);
}
@media (max-height: 32rem) {
  .strategy-guide {
    font-size: 0.8125rem;
    line-height: 1.125rem;
  }
}
.backup-fields h3,
.backup-options summary {
  display: flex;
  align-items: center;
  gap: var(--ui-space-2);
}
.backup-fields :is(h3, summary) svg {
  color: var(--ui-primary);
  width: 1.125rem;
  height: 1.125rem;
  flex-shrink: 0;
}
.backup-options summary {
  list-style: none;
  cursor: pointer;
  min-height: var(--ui-control-height);
  border-radius: var(--ui-radius);
  background: var(--ui-subtle);
  padding: var(--ui-space-2) var(--ui-space-3);
  font-weight: 550;
}
.backup-options summary::-webkit-details-marker {
  display: none;
}
.backup-options[open] summary > svg:last-child {
  transform: rotate(180deg);
}
.create-fields .option-error {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--ui-space-1) var(--ui-space-2);
  overflow-wrap: anywhere;
  color: var(--ui-danger);
}
.create-fields .ui-tags {
  padding-inline: var(--ui-space-2);
}
@media (max-width: 47.999rem) {
  .create-fields {
    gap: var(--ui-space-5);
  }
  .create-fields :is(.source-settings, .timing-settings, .objectives, .schedule) {
    gap: var(--ui-space-3);
  }
}
@media (min-width: 34rem) and (max-width: 47.999rem) {
  .create-fields .schedule:has(.intervals) {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: start;
  }
  .create-fields .schedule.recurring:has(.intervals) {
    grid-template-columns: minmax(0, 1.5fr) repeat(2, minmax(0, 1fr));
  }
  .create-fields .intervals {
    display: contents;
  }
  .edit-fields {
    gap: var(--ui-space-4);
  }
  .edit-fields .source-settings,
  .edit-fields .timing-settings {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: start;
    gap: var(--ui-space-3);
  }
  .edit-fields .source-settings > :first-child,
  .edit-fields h3,
  .edit-fields .objectives {
    grid-column: 1 / -1;
  }
  .edit-fields .schedule,
  .edit-fields .intervals {
    display: contents;
  }
  .edit-fields .three-fields {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .edit-fields .ui-tags {
    padding-inline: var(--ui-space-2);
  }
  .edit-fields .objectives {
    gap: var(--ui-space-3);
  }
}
</style>
