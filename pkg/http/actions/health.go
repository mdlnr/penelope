package actions

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/ottogroup/penelope/pkg/builder"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"go.opentelemetry.io/otel"
)

func NewBackupHealthHandler(processors *builder.ProcessorBuilder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, span := otel.Tracer("").Start(r.Context(), "BackupHealthHandler.ServeHTTP")
		defer span.End()
		w.Header().Set("Cache-Control", "no-store")
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(query["project"]) > 1 || len(query["indicator"]) > 1 {
			http.Error(w, "Invalid health query", http.StatusBadRequest)
			return
		}
		req := requestobjects.HealthRequest{Project: query.Get("project"), Indicator: query.Get("indicator")}
		switch req.Indicator {
		case "", "unresolved_sources", "stuck_jobs", "overdue_backups", "failed_jobs_in_window", "rpo_at_risk_sources", "rpo_unknown_sources":
		default:
			http.Error(w, "Invalid health indicator", http.StatusBadRequest)
			return
		}
		req.Page.Size = 25
		if query.Has("size") {
			req.Page.Size, err = strconv.Atoi(query.Get("size"))
		}
		if err == nil && query.Has("page") {
			req.Page.Number, err = strconv.Atoi(query.Get("page"))
		}
		if err != nil || req.Page.Size < 1 || req.Page.Size > 100 || req.Page.Number < 0 || req.Page.Number > 1_000_000/req.Page.Size {
			http.Error(w, "Invalid health page or size", http.StatusBadRequest)
			return
		}
		handleRequestByProcessor(ctx, w, r, req, http.StatusOK, processors.ProcessorForHealth)
	}
}
