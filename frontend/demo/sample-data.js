(() => {
  const projects = ["demo-analytics", "demo-platform", "demo-commerce"];
  const sources = [
    "orders",
    "media-archive",
    "inventory",
    "audit-logs",
    "sales",
    "event-stream",
    "warehouse",
    "reports-daily",
  ];
  const now = Date.now();
  let backups = sources.map((source, i) => ({
    id: "demo-" + (i + 1),
    project: projects[i % 3],
    type: i % 2 ? "CloudStorage" : "BigQuery",
    strategy: i % 3 === 1 ? "Mirror" : "Snapshot",
    status: ["Running", "Running", "Paused", "Running", "Finished", "NotStarted", "Running", "Paused"][i],
    created: new Date(now - (i + 2) * 86400000).toISOString(),
    updated: new Date(now - i * 3600000).toISOString(),
    sink: "demo-backup-" + source,
    sink_project: "demo-recovery",
    target: { region: "EU", storage_class: "STANDARD" },
    gcs_options: i % 2 ? { bucket: source } : undefined,
    bigquery_options: i % 2 ? undefined : { dataset: source },
    data_owner: "Data team",
    data_availability_class: "Standard",
    description: "Sample backup for " + source,
    recovery_point_objective: 24,
    recovery_time_objective: 60,
    snapshot_options: { frequency_in_hours: 24, lifetime_in_days: 30 },
    mirror_options: { lifetime_in_days: 30 },
    trashcan_cleanup_status: "Noop",
  }));
  function api(path, method, p, q) {
    const id = path.split("/")[2],
      b = backups.find((x) => x.id === id);
    if (path === "/users/me")
      return {
        User: { Email: "demo@example.com" },
        RoleBindings: projects.map((Project) => ({ Project, Role: "Admin" })),
      };
    if (path === "/backups") {
      if (method === "POST") {
        let row = {
          ...p,
          id: "demo-" + Date.now(),
          status: "NotStarted",
          created: new Date().toISOString(),
          sink: "demo-target",
          sink_project: "demo-recovery",
        };
        backups.unshift(row);
        return row;
      }
      if (method === "PATCH") {
        let x = backups.find((x) => x.id === p.backup_id);
        if (!x) throw Error();
        if (p.status) x.status = p.status;
        else {
          Object.assign(x, p);
          x.snapshot_options = {
            ...x.snapshot_options,
            lifetime_in_days: p.snapshot_ttl,
            frequency_in_hours: p.snapshot_frequency_in_hours,
          };
          x.mirror_options = { lifetime_in_days: p.mirror_ttl };
          x.bigquery_options = { ...x.bigquery_options, table: p.table, excluded_tables: p.excluded_tables };
          x.gcs_options = { ...x.gcs_options, include_prefixes: p.include_path, exclude_prefixes: p.exclude_path };
          x.target = { ...x.target, archive_ttm: p.archive_ttm };
        }
        return x;
      }
      return { backups };
    }
    if (path === "/backups/calculate")
      return {
        costs: Array.from({ length: 12 }, (_, i) => ({
          period: i + 1,
          cost: 8 + i * 1.35,
          size_in_bytes: 107374182400,
        })),
      };
    if (path === "/backups/compliance")
      return {
        checks: [
          { passed: true, description: "Sample check", details: "Illustrative result only. No live checks run." },
        ],
      };
    if (path.startsWith("/backups/") && b) {
      const jobs = Array.from({ length: 16 }, (_, i) => ({
        id: "job-" + i,
        foreign_job_id: "sample-" + i,
        status: "FinishedOk",
        updated: new Date(now - i * 86400000).toISOString(),
        source: b.project,
      }));
      let size = Number(q.get("size")) || 10,
        start = Number(q.get("page")) * size;
      return { ...b, jobs: jobs.slice(start, start + size), jobs_total: 16, recoverable_jobs_total: 16 };
    }
    if (path.startsWith("/restore/")) return { actions: [{ action: "# Demo only — no live recovery command" }] };
    if (path.startsWith("/trashcans/") && b) {
      b.trashcan_cleanup_status = "Scheduled";
      return {};
    }
    if (path === "/config/regions") return { regions: ["EU", "EUROPE-WEST3", "US"] };
    if (path === "/config/storage_classes") return { storage_classes: ["STANDARD", "NEARLINE", "COLDLINE", "ARCHIVE"] };
    if (path.startsWith("/datasets/")) return { datasets: sources.filter((_, i) => !(i % 2)) };
    if (path.startsWith("/buckets/")) return { buckets: sources.filter((_, i) => i % 2) };
    if (path.startsWith("/sourceProject/"))
      return { source_project: { data_owner: "Data team", availability_class: "Standard" } };
    throw Error("Unsupported demo endpoint");
  }
  window.fetch = async (url, o = {}) => {
    const u = new URL(url, "http://localhost");
    if (!u.pathname.startsWith("/api/")) throw Error("Offline");
    await new Promise((r) => setTimeout(r, 90));
    return Response.json(api(u.pathname.slice(4), o.method, JSON.parse(o.body || "{}"), u.searchParams));
  };
})();
