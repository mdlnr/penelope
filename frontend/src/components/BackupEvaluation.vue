<script setup lang="ts">
import ComplianceCheck from "@/components/ComplianceCheck.vue";
import EvaluationSection from "@/components/EvaluationSection.vue";
import PricePrediction from "@/components/PricePrediction.vue";
import { useBackupPreview } from "@/components/useBackupPreview";
import { isDeleted } from "@/helpers/backups";
import { complianceSummary, estimateUnavailable, storageEstimate } from "@/helpers/evaluation";
import { t } from "@/i18n";
import { type Backup, DefaultService } from "@/models/api";
import { UiButton, UiCheckbox } from "@company/ui";
import {
  ChartNoAxesCombined,
  ChartSpline,
  ChevronDown,
  CircleAlert,
  CircleCheck,
  RefreshCw,
  ShieldCheck,
  Table2,
} from "@lucide/vue";
import { computed, reactive, ref } from "vue";

const props = defineProps<{ backup: Backup; review?: boolean }>();
const unavailable = computed(() => estimateUnavailable(props.backup));
const costs = reactive(
  useBackupPreview(
    () => (unavailable.value ? undefined : props.backup),
    DefaultService.postBackupsCalculate,
    () => t("cost.error"),
  ),
);
const compliance = reactive(
  useBackupPreview(
    () => (isDeleted(props.backup) ? undefined : props.backup),
    DefaultService.postBackupsCompliance,
    () => t("checks.error"),
  ),
);
const estimate = computed(() => storageEstimate(costs.result?.costs));
const noEstimate = computed(() =>
  unavailable.value
    ? t(`cost.${unavailable.value}`)
    : estimate.value.points.some((point) => Number.isFinite(point.cost))
      ? ""
      : costs.result?.unavailable_reason || t("cost.empty"),
);
const checks = computed(() => complianceSummary(compliance.result?.checks));
const checkSection = ref<InstanceType<typeof EvaluationSection>>();
const canFilter = computed(() => checks.value.issues > 0 && checks.value.passed > 0);
const issuesOnly = ref(false);
const showTable = ref(false);
const busy = computed(() => costs.loading || compliance.loading);
const refreshLabel = computed(() => (unavailable.value ? t("checks.refresh") : t("cost.refresh")));
function refresh() {
  if (busy.value) return;
  if (!unavailable.value) costs.retry();
  compliance.retry();
}
</script>

<template>
  <div class="backup-evaluation wrap-anywhere">
    <div class="overview">
      <dl aria-live="polite">
        <div>
          <dt>{{ estimate.title }}</dt>
          <dd :class="{ missing: !estimate.amount }">
            {{ costs.loading ? t("cost.estimating") : (estimate.amount ?? t("form.unavailable")) }}
          </dd>
        </div>
        <div v-if="!unavailable" class="volume">
          <dt>{{ t("cost.size") }}</dt>
          <dd>{{ estimate.size ?? "—" }}</dd>
        </div>
        <div class="check-count">
          <dt>{{ t("checks.passedTitle") }}</dt>
          <dd v-if="compliance.loading" class="missing">{{ t("checks.checking") }}</dd>
          <dd v-else :class="!checks.rows.length ? 'missing' : checks.issues ? 'attention' : 'passed'">
            <button type="button" class="jump" :title="t('checks.view')" @click="checkSection?.focusHeading()">
              <span class="ui-sr-only">{{ t("checks.view") }}. </span>
              <template v-if="checks.rows.length">
                <CircleAlert v-if="checks.issues" aria-hidden="true" />
                <CircleCheck v-else aria-hidden="true" />
                <span aria-hidden="true">{{
                  t("checks.count", { passed: checks.passed, total: checks.rows.length })
                }}</span>
                <span class="ui-sr-only">{{
                  t("checks.result", { passed: checks.passed, total: checks.rows.length })
                }}</span>
              </template>
              <template v-else>{{ t("form.unavailable") }}</template>
              <ChevronDown aria-hidden="true" />
            </button>
          </dd>
        </div>
      </dl>
      <UiButton
        v-if="!isDeleted(backup)"
        variant="outline"
        :loading="busy"
        :aria-label="refreshLabel"
        :title="refreshLabel"
        @click="refresh"
      >
        <RefreshCw v-if="!busy" aria-hidden="true" /><span>{{ t("common.refresh") }}</span>
      </UiButton>
    </div>

    <div class="results">
      <EvaluationSection
        :title="estimate.points.length > 1 ? t('cost.monthly') : t('cost.details')"
        :request="costs"
        :progress="t('cost.progress')"
        :empty="noEstimate"
        :retry-label="t('cost.retry')"
      >
        <template #icon><ChartNoAxesCombined /></template>
        <template #action>
          <UiButton
            v-if="estimate.canChart"
            size="sm"
            variant="outline"
            :aria-label="showTable ? t('cost.showChart') : t('cost.showTable')"
            @click="showTable = !showTable"
          >
            <ChartSpline v-if="showTable" aria-hidden="true" /><Table2 v-else aria-hidden="true" />
            {{ showTable ? t("cost.chart") : t("cost.table") }}
          </UiButton>
        </template>
        <PricePrediction :backup="backup" :estimate="estimate" :show-table="showTable" :review="review" />
      </EvaluationSection>

      <EvaluationSection
        ref="checkSection"
        :title="t('checks.title')"
        :request="compliance"
        :progress="t('checks.progress')"
        :empty="checks.rows.length ? '' : t('checks.empty')"
        :retry-label="t('checks.retry')"
      >
        <template #icon><ShieldCheck /></template>
        <template #action>
          <UiCheckbox v-if="canFilter" v-model="issuesOnly" :label="t('checks.issues', checks.issues)" />
        </template>
        <ComplianceCheck :summary="checks" :issues-only="canFilter && issuesOnly" />
      </EvaluationSection>
    </div>
  </div>
</template>

<style scoped>
.backup-evaluation {
  container: evaluation / inline-size;
  min-width: 0;
  font-variant-numeric: tabular-nums;
}
.overview,
.overview dl,
.overview dd {
  display: flex;
  align-items: center;
  gap: var(--ui-space-3);
}
.overview {
  padding: 0.875rem 1rem;
  background: var(--ui-subtle);
  border-radius: var(--ui-radius-lg);
}
.overview dl {
  flex: 1;
  min-width: 0;
}
.overview dl > div {
  flex: 1;
  min-width: 0;
}
.overview dt {
  color: var(--ui-muted);
  font-size: 0.8125rem;
}
.overview dd {
  gap: 0.375rem;
  line-height: 1.3;
  font-size: var(--ui-text-lg);
  font-weight: 650;
}
.overview dd svg {
  width: 1.0625rem;
  height: 1.0625rem;
  flex-shrink: 0;
}
.check-count {
  position: relative;
}
.jump {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  cursor: pointer;
  border-radius: var(--ui-radius-sm);
}
.jump::after {
  position: absolute;
  inset: 0;
  content: "";
}
.jump:hover {
  text-decoration: underline;
  text-underline-offset: 0.1875rem;
}
.overview .missing {
  font-size: var(--ui-text-md);
  color: var(--ui-muted);
}
.passed {
  color: var(--ui-success);
}
.attention {
  color: var(--ui-warning);
}
.results {
  margin-top: var(--ui-space-4);
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 2rem;
  align-items: start;
}
@container evaluation (max-width: 43rem) {
  .results {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--ui-space-5);
  }
  .overview > button {
    width: 2.5rem;
    padding: 0;
    flex-shrink: 0;
  }
  .overview > button span {
    display: none;
  }
}
@container evaluation (max-width: 26rem) {
  .overview {
    padding: 0.75rem;
    gap: 0.5rem;
  }
  .overview .volume {
    display: none;
  }
  .overview dd {
    font-size: 1.125rem;
  }
  .overview .missing {
    font-size: 0.875rem;
  }
}
</style>
