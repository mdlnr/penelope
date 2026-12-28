package processor

import (
	"context"
	"fmt"
	"github.com/go-pg/pg/v10"
	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/pkg/errors"
	"go.opentelemetry.io/otel"
	"net/http"
)

func NewTrashcanCleanUpProcessorFactory(tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, credentialsProvider secret.SecretProvider) TrashcanCleanUpProcessorFactory {
	return &trashcanCleanUpProcessorFactory{
		tokenSourceProvider: tokenSourceProvider,
		credentialsProvider: credentialsProvider,
	}
}

type TrashcanCleanUpProcessorFactory interface {
	CreateProcessor(ctxIn context.Context) (Operation[requestobjects.TrashcanCleanUpRequest, requestobjects.TrashcanCleanUpResponse], error)
}

// TrashcanCleanUpProcessorFactory create Process for TrashcanCleanUp
type trashcanCleanUpProcessorFactory struct {
	tokenSourceProvider impersonate.TargetPrincipalForProjectProvider
	credentialsProvider secret.SecretProvider
}

func (p *trashcanCleanUpProcessorFactory) CreateProcessor(ctxIn context.Context) (Operation[requestobjects.TrashcanCleanUpRequest, requestobjects.TrashcanCleanUpResponse], error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*trashcanCleanUpProcessorFactory).CreateProcessor")
	defer span.End()

	backupRepository, err := repository.NewBackupRepository(ctx, p.credentialsProvider)
	if err != nil {
		glog.Error(err)
		return &trashcanCleanUpProcessor{}, err
	}

	return &trashcanCleanUpProcessor{
		backupRepository:    backupRepository,
		tokenSourceProvider: p.tokenSourceProvider,
	}, nil
}

type trashcanCleanUpProcessor struct {
	backupRepository    repository.BackupRepository
	tokenSourceProvider impersonate.TargetPrincipalForProjectProvider
}

func (p *trashcanCleanUpProcessor) Process(ctxIn context.Context, args *Argument[requestobjects.TrashcanCleanUpRequest]) (requestobjects.TrashcanCleanUpResponse, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*trashcanCleanUpProcessor).Process")
	defer span.End()

	var request = &args.Request

	backup, err := p.backupRepository.GetBackup(ctx, request.BackupID)
	if err != nil {
		if errors.Is(err, pg.ErrNoRows) {
			return requestobjects.TrashcanCleanUpResponse{}, requestobjects.ApiError{
				Code:    404,
				Message: fmt.Sprintf("no backup with id %q found", request.BackupID),
			}
		}
		return requestobjects.TrashcanCleanUpResponse{}, errors.Wrapf(err, "get backup failed %s", request.BackupID)
	}

	if !auth.CheckRequestIsAllowed(args.Principal, requestobjects.Cleanup, backup.SourceProject) {
		return requestobjects.TrashcanCleanUpResponse{}, requestobjects.ApiError{Code: http.StatusForbidden, Message: "Only project owners can clean up the trashcan"}
	}
	if !backup.SupportsTrashcan() {
		return requestobjects.TrashcanCleanUpResponse{}, requestobjects.ApiError{Code: http.StatusBadRequest, Message: "Trashcan cleanup requires a Cloud Storage mirror with an available destination"}
	}

	err = p.backupRepository.MarkTrashcanCleanup(ctx, backup.ID, repository.TrashcanCleanup{
		Status: repository.ScheduledTrashcanCleanupStatus,
	})
	if errors.Is(err, repository.ErrTrashcanCleanupConflict) {
		return requestobjects.TrashcanCleanUpResponse{}, requestobjects.ApiError{Code: http.StatusConflict, Message: err.Error()}
	}
	if err != nil {
		return requestobjects.TrashcanCleanUpResponse{}, errors.Wrapf(err, "mark trashcan cleanup status failed %s", backup.ID)
	}

	return requestobjects.TrashcanCleanUpResponse{}, nil
}
