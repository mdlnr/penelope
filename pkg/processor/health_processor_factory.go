package processor

import (
	"context"
	"net/http"
	"time"

	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
)

type HealthProcessorFactory interface {
	CreateProcessor(context.Context) (Operation[requestobjects.HealthRequest, repository.HealthReport], error)
}

type healthProcessorFactory struct {
	credentials secret.SecretProvider
}

func NewHealthProcessorFactory(credentials secret.SecretProvider) HealthProcessorFactory {
	return healthProcessorFactory{credentials}
}

func (f healthProcessorFactory) CreateProcessor(ctx context.Context) (Operation[requestobjects.HealthRequest, repository.HealthReport], error) {
	store, err := service.NewStorageService(ctx, f.credentials)
	if err != nil {
		return nil, err
	}
	return healthProcessor{repository.NewInspection(store.DB())}, nil
}

type healthProcessor struct {
	inspect repository.Inspect
}

func (p healthProcessor) Process(ctx context.Context, args *Argument[requestobjects.HealthRequest]) (repository.HealthReport, error) {
	var report repository.HealthReport
	req := args.Request
	// Scope the aggregate itself. Filtering rows after paging would leak counts.
	var projects []string
	if args.Principal != nil {
		for _, binding := range args.Principal.RoleBindings {
			if binding.Project != "" && (req.Project == "" || req.Project == binding.Project) &&
				auth.CheckRequestIsAllowed(args.Principal, requestobjects.Listing, binding.Project) {
				projects = append(projects, binding.Project)
			}
		}
	}
	if len(projects) == 0 {
		return report, requestobjects.ApiError{Code: http.StatusForbidden, Message: "Project access denied"}
	}

	now := time.Now().UTC()
	err := p.inspect(ctx, func(r repository.Inspection) error {
		var err error
		report, err = r.Health(repository.HealthFilter{
			Projects: projects, Since: now.Add(-24 * time.Hour), AsOf: now,
			Indicator: req.Indicator, Offset: req.Page.Number * req.Page.Size, Limit: req.Page.Size,
		})
		return err
	})
	if err != nil {
		glog.Errorf("Could not read backup health: %v", err)
		return repository.HealthReport{}, requestobjects.ApiError{Code: http.StatusInternalServerError, Message: "Backup health unavailable"}
	}
	return report, nil
}
