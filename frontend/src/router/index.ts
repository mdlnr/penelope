import { usePrincipalStore, useRouteStore } from "@/stores";
import { RouteRecordRaw, createMemoryHistory, createRouter, createWebHistory } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    path: "/",
    name: "home",
    component: () => import("@/pages/Home.vue"),
  },
  {
    path: "/health",
    name: "health",
    component: () => import("@/pages/Health.vue"),
  },
  {
    path: "/login",
    name: "login",
    component: () => import("@/views/Login.vue"),
  },
  // otherwise, redirect to home
  {
    path: "/:pathMatch(.*)*",
    redirect: "/",
    meta: {
      drawer: {
        visible: false,
      },
    },
  },
];

const router = createRouter({
  // Keep the scenario URL intact across login and support the standalone file demo.
  history: import.meta.env.MODE === "mock" ? createMemoryHistory() : createWebHistory(import.meta.env.BASE_URL),
  routes,
});

const debug = import.meta.env.VITE_ENV !== "prod";
router.beforeResolve((to, from) => {
  const store = usePrincipalStore();
  const currentUser = store.principal;

  // route to login page when user is not authenticated
  if (to.name != "login" && (!currentUser || !currentUser.isValid())) {
    if (debug) {
      console.warn(
        `${from.path} -> ${to.path}: user not authenticated, redirect to /login with returnUrl: ${
          to.path
        } and query: ${Object.keys(to.query)
          .map((key) => `${key}=${to.query[key]?.toString() || ""}`)
          .join("&")}`,
      );
    }
    useRouteStore().returnUrl = to.path;
    return { name: "login" };
  }
});

export default router;
