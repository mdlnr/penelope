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
import { formatDays, sourceName } from "@/helpers/backups";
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
const strategies = [BackupStrategy.SNAPSHOT, BackupStrategy.ONESHOT, BackupStrategy.MIRROR].map((value) => ({
  value,
  label: strategyLabels[value],
}));
const strategyGuide = computed(() => {
  const bucket = draft.value.type === BackupType.CLOUD_STORAGE;
  return {
    [BackupStrategy.SNAPSHOT]: tables.value
      ? "Save a separate copy of each table on a schedule you set."
      : bucket
        ? "Copy on your schedule. Keep deleted files and replace changed ones."
        : "Back up at an interval you choose, such as every 6 hours.",
    [BackupStrategy.ONESHOT]: "Run once, for example before a migration. No later updates.",
    [BackupStrategy.MIRROR]: tables.value
      ? "Copy changed tables or partitions to Cloud Storage every hour."
      : bucket
        ? "Sync hourly. Deleted files move to the backup’s trash."
        : "Check for changes every hour and update the Cloud Storage copy.",
  };
});
const strategyHint = computed(() => {
  const strategy = draft.value.strategy;
  const lock = "You can’t switch strategies after creation.";
  return strategy ? strategyGuide.value[strategy] + " " + lock : lock;
});
const intervalHint = computed(() => {
  const hours = draft.value.snapshot_options.frequency_in_hours;
  if (!hours || hours < 1 || !Number.isInteger(hours)) return "Enter 24 for daily snapshots.";
  if (hours === 24) return "One scheduled run per day.";
  if (24 % hours === 0) return `${24 / hours} scheduled runs per day.`;
  if (hours % 24 === 0) return `Every ${formatDays(hours / 24)}.`;
  return `Every ${hours} hours.`;
});
const intervalHelp = computed(() => {
  const rpo = draft.value.recovery_point_objective;
  const goal = rpo && rpo > 0 && Number.isInteger(rpo) ? `your ${rpo}-hour RPO` : "the recovery point objective (RPO)";
  return `Set the hours between snapshots. Choose an interval no longer than ${goal} and allow time for each backup to finish.`;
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
    return previousLifetime.value
      ? "Enter a whole number of days, at least 1."
      : "Enter whole days or use 0 for no expiry.";
  const expiry = days ? "expires after " + formatDays(days) : "has no age limit";
  if (draft.value.strategy === BackupStrategy.ONESHOT)
    return `This copy ${expiry}. If you set an expiry, no later snapshot takes its place.`;
  if (draft.value.strategy === BackupStrategy.MIRROR)
    return `Each mirrored file ${expiry}. Hourly checks don’t reset the age of unchanged files, even if they still exist in the source.`;
  if (native.value)
    return `Each BigQuery snapshot ${expiry}. Changing retention later also affects existing snapshots.`;
  if (tables.value) return `Each table export ${expiry}. A new backup doesn’t extend the life of earlier copies.`;
  return `Each backup file ${expiry}. A new version of a file can still replace the old copy.`;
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
      return "This also changes existing snapshots. Older snapshots may expire immediately.";
  } else if (draft.value.strategy === BackupStrategy.ONESHOT) {
    return "The entire one-time backup will expire after this period.";
  } else if (draft.value.strategy === BackupStrategy.MIRROR) {
    return "If the source stops changing, all mirrored data can expire.";
  }
  return "";
});
</script>

<template>
  <div class="backup-fields grid gap-6 md:grid-cols-2" :class="editing ? 'edit-fields' : 'create-fields'">
    <div class="source-settings grid gap-4 content-start min-w-0">
      <section v-if="!editing" class="grid gap-3 min-w-0">
        <h3><FolderInput aria-hidden="true" /> Source</h3>
        <slot name="source" />
        <details v-if="sourceName(draft)" :key="sourceName(draft)" class="backup-options">
          <summary>
            <ListFilter aria-hidden="true" />
            {{ tables ? "Table filters" : "Path filters" }}
            <span class="ml-auto text-xs" :class="conflict ? 'text-destructive' : 'text-muted-foreground'">
              {{ conflict ? "Conflicting filters" : filterSummary(draft) }}
            </span>
            <ChevronDown aria-hidden="true" />
          </summary>
          <div class="grid gap-3 pt-3 min-[32rem]:grid-cols-2 items-start">
            <BackupFilters v-model="draft" v-model:pending="pendingFilter" :conflict="conflict" />
          </div>
          <p v-if="hasFilters" class="mt-1 text-xs text-muted-foreground">Changing the source clears these filters.</p>
        </details>
      </section>
      <UiInput
        label="Description"
        :placeholder="editing ? undefined : 'Optional, e.g. Before migration'"
        :required="!!original?.description"
        :error="original?.description && !draft.description ? 'An existing description cannot be cleared.' : undefined"
        v-model="draft.description"
      />
      <template v-if="editing">
        <h3 class="mt-1"><ListFilter aria-hidden="true" /> {{ tables ? "Table selection" : "Path selection" }}</h3>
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
          <h3><CalendarClock aria-hidden="true" /> Schedule &amp; retention</h3>
          <UiHelp
            v-if="!editing"
            label="Compare strategies"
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
          label="Strategy"
          required
          :options="strategies"
          placeholder="Choose a strategy"
          v-model="draft.strategy"
          :hint="strategyHint"
        />
        <div v-if="draft.strategy" class="intervals grid items-start gap-3" :class="{ 'grid-cols-2': recurring }">
          <UiInput
            v-if="recurring"
            label="Interval (hours)"
            type="number"
            min="1"
            required
            :hint="intervalHint"
            :help="intervalHelp"
            v-model="draft.snapshot_options.frequency_in_hours"
          />
          <UiInput
            label="Retention (days)"
            :placeholder="previousLifetime ? undefined : '0'"
            type="number"
            :min="previousLifetime ? 1 : 0"
            :required="!!previousLifetime"
            :hint="previousLifetime ? 'Minimum 1 day.' : '0 disables automatic expiry.'"
            :help="retentionHelp"
            v-model="lifetimeOptions.lifetime_in_days"
          />
        </div>
        <p v-if="missesObjective" role="status" class="col-span-full text-warning">
          The snapshot interval exceeds your RPO of {{ draft.recovery_point_objective }} h.
        </p>
        <p v-if="retentionWarning" role="status" class="col-span-full text-warning">{{ retentionWarning }}</p>
      </section>
      <template v-if="editing">
        <UiInput
          v-if="!native"
          label="Archive after (days)"
          :placeholder="previousArchive ? undefined : '0'"
          type="number"
          :min="previousArchive ? 1 : 0"
          :required="!!previousArchive"
          :hint="previousArchive ? 'Minimum 1 day.' : '0 disables archiving.'"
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
