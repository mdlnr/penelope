<script setup lang="ts">
import { useNavigate } from "@/router/navigate";
import { usePrincipalStore, useRouteStore } from "@/stores";
import { UiButton, UiDialog } from "@company/ui";
import { onMounted, ref } from "vue";
import { useRouter } from "vue-router";

const loginWaitDialog = ref(true);
const loginFailed = ref(false);

const retryLogin = () => location.reload();

onMounted(() => {
  const principalStore = usePrincipalStore();
  const router = useRouter();
  const navigateTo = useNavigate();
  const routerStore = useRouteStore();

  principalStore.principal
    .initPrincipal()
    .then(() => {
      loginWaitDialog.value = false;
      console.log("User logged in. Redirecting");
      if (routerStore.returnUrl == "") {
        routerStore.returnUrl = "/";
      }
      navigateTo(router, { path: routerStore.returnUrl }).then(() => principalStore.finalizePrincipal());
    })
    .catch(() => (loginFailed.value = true));
});
</script>

<template>
  <UiDialog
    v-model="loginWaitDialog"
    persistent
    size="sm"
    :loading="!loginFailed"
    :title="loginFailed ? 'Login failed' : 'Signing in'"
    :description="loginFailed ? 'Could not load your user information.' : 'Loading your account…'"
  >
    <UiButton v-if="loginFailed" @click="retryLogin">Retry</UiButton>
  </UiDialog>
</template>
