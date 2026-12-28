package processor

import (
	"context"

	"github.com/ottogroup/penelope/pkg/http/auth/model"
	"github.com/ottogroup/penelope/pkg/repository"
)

// Arguments for a Processor
type Argument[R any] struct {
	Request   R
	Principal *model.Principal
}

// Operations define operations for processors
type Operation[T, R any] interface {
	Process(context.Context, *Argument[T]) (R, error)
}

// User actions may pause, resume, or request cleanup. Only workers set completion states.
func isBackupStatusTransitionValid(current, next repository.BackupStatus) bool {
	switch current {
	case repository.NotStarted, repository.Prepared:
		return next == repository.Paused || next == repository.ToDelete
	case repository.Finished, repository.BackupFailed, repository.BackupIncomplete, repository.Provisioning:
		return next == repository.ToDelete
	case repository.Paused, repository.BackupSourceDeleted:
		return next == repository.NotStarted || next == repository.ToDelete
	}
	return false
}
