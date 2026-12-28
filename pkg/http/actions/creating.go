package actions

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/ottogroup/penelope/pkg/builder"
	"github.com/ottogroup/penelope/pkg/processor"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"go.opentelemetry.io/otel"
)

type AddBackupHandler struct {
	processorBuilder *builder.ProcessorBuilder
}

func NewAddBackupHandler(processorBuilder *builder.ProcessorBuilder) *AddBackupHandler {
	return &AddBackupHandler{processorBuilder: processorBuilder}
}

// HandleAddBackup will handle Creating operation
func (dl *AddBackupHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("").Start(r.Context(), "AddBackupHandler.ServeHTTP")
	defer span.End()

	bodyBytes, err := io.ReadAll(r.Body)
	if !checkRequestBodyIsValid(w, err) {
		return
	}

	var request requestobjects.CreateRequest
	err = json.Unmarshal(bodyBytes, &request)
	body := string(bodyBytes)
	if !checkParsingBodyIsValid(w, err, body) {
		return
	}
	if !validateCreateRequest(w, request, body) {
		return
	}

	handleRequestByProcessor(ctx, w, r, request, http.StatusCreated, dl.processorBuilder.ProcessorForCreating)
}

func getUnsetMandatoryFields(request requestobjects.CreateRequest) []string {
	var unsetMandatoryFields []string

	if request.TargetOptions.Region == "" && !request.BigQueryOptions.UseNativeTableSnapshots {
		unsetMandatoryFields = append(unsetMandatoryFields, "region")
	} else if request.Type == "" {
		unsetMandatoryFields = append(unsetMandatoryFields, "type")
	} else if request.Strategy == "" {
		unsetMandatoryFields = append(unsetMandatoryFields, "strategy")
	} else if request.Project == "" {
		unsetMandatoryFields = append(unsetMandatoryFields, "project")
	}

	return unsetMandatoryFields
}

func checkMandatoryFieldsAreSet(w http.ResponseWriter, unsetMandatoryFields []string, body string) bool {
	if len(unsetMandatoryFields) > 0 {
		logMsg := fmt.Sprintf("Error request does not contain all mandatory fields\n body: %s", body)
		respMsg := fmt.Sprintf("Request does not contain all mandatory fields: %s", strings.Join(unsetMandatoryFields, ", ")) + "\n"
		prepareResponse(w, logMsg, respMsg, http.StatusBadRequest)

		return false
	}

	return true
}

func checkStrategyIsValid(w http.ResponseWriter, strategy string, body string) bool {
	validStrategy := false
	for _, s := range repository.Strategies {
		if s.EqualTo(strategy) {
			validStrategy = true
			break
		}
	}

	if !validStrategy {
		logMsg := fmt.Sprintf("Error unknown strategy %s\n body: %s", strategy, body)
		respMsg := "Provided unknown strategy: " + strategy
		prepareResponse(w, logMsg, respMsg, http.StatusBadRequest)
		return false
	}

	return true
}

func checkTypeIsValid(w http.ResponseWriter, backupType string, body string) bool {
	validType := false
	for _, t := range repository.BackupTypes {
		if t.EqualTo(backupType) {
			validType = true
			break
		}
	}

	if !validType {
		logMsg := fmt.Sprintf("Error unknown backup type %s\n body: %s", backupType, body)
		respMsg := "Provided unknown backup type: " + backupType
		prepareResponse(w, logMsg, respMsg, http.StatusBadRequest)
		return false
	}

	return true
}

func checkRegionIsValid(w http.ResponseWriter, region string, body string) bool {
	validRegion := false
	for _, r := range processor.Regions {
		if r.EqualTo(region) {
			validRegion = true
			break
		}
	}

	if !validRegion {
		logMsg := fmt.Sprintf("Error invalid region %s\n body: %s", region, body)
		respMsg := "Provided invalid region: " + region
		prepareResponse(w, logMsg, respMsg, http.StatusBadRequest)
		return false
	}

	return true
}

func checkStorageClassIsValid(w http.ResponseWriter, storageClass string, body string) bool {
	if storageClass == "" { // this will fall back to default
		return true
	}

	validRegion := false

	for _, r := range processor.StorageClasses {
		if r.EqualTo(storageClass) {
			validRegion = true
			break
		}
	}

	if !validRegion {
		logMsg := fmt.Sprintf("Error invalid storage class %s\n body: %s", storageClass, body)
		respMsg := "Provided invalid storage class: " + storageClass
		prepareResponse(w, logMsg, respMsg, http.StatusBadRequest)
		return false
	}

	return true
}

func checkSourceOptionsAreValid(w http.ResponseWriter, request requestobjects.CreateRequest) bool {
	if repository.BigQuery.EqualTo(request.Type) && request.BigQueryOptions.Dataset == "" {
		logMsg := "Error bigquery backup type missing mandatory dataset field"
		respMsg := "Missing mandatory bigquery dataset name"
		prepareResponse(w, logMsg, respMsg, http.StatusBadRequest)
		return false
	} else if repository.CloudStorage.EqualTo(request.Type) && request.GCSOptions.Bucket == "" {
		logMsg := "Error cloudstorage backup type missing mandatory bucket field"
		respMsg := "Missing mandatory cloudstorage bucket name"
		prepareResponse(w, logMsg, respMsg, http.StatusBadRequest)
		return false
	}

	return true
}
func checkRecoveryPointsAreValid(w http.ResponseWriter, recoveryPointObjective, recoveryTimeObjective int) bool {
	if recoveryPointObjective <= 0 {
		logMsg := "Error recovery point objective must be greater than 0"
		respMsg := "Recovery point objective must be greater than 0"
		prepareResponse(w, logMsg, respMsg, http.StatusBadRequest)
		return false
	} else if recoveryTimeObjective <= 0 {
		logMsg := "Error recovery time objective must be greater than 0"
		respMsg := "Recovery time objective must be greater than 0"
		prepareResponse(w, logMsg, respMsg, http.StatusBadRequest)
		return false
	}

	return true
}

func validateCreateRequest(w http.ResponseWriter, request requestobjects.CreateRequest, body string) bool {
	return validateBackupOptions(w, request, body) &&
		checkRecoveryPointsAreValid(w, request.RecoveryPointObjective, request.RecoveryTimeObjective)
}

// Creation and both previews must accept the same source and destination.
func validateBackupOptions(w http.ResponseWriter, request requestobjects.CreateRequest, body string) bool {
	if !checkMandatoryFieldsAreSet(w, getUnsetMandatoryFields(request), body) ||
		!checkStrategyIsValid(w, request.Strategy, body) ||
		!checkTypeIsValid(w, request.Type, body) ||
		!checkSourceOptionsAreValid(w, request) {
		return false
	}
	if request.BigQueryOptions.UseNativeTableSnapshots {
		if !repository.BigQuery.EqualTo(request.Type) || !repository.Snapshot.EqualTo(request.Strategy) {
			const msg = "Native snapshots require a BigQuery snapshot backup"
			prepareResponse(w, msg, msg, http.StatusBadRequest)
			return false
		}
		return true
	}

	target := request.TargetOptions
	if !checkRegionIsValid(w, target.Region, body) {
		return false
	}
	if target.DualRegion != "" && !processor.ValidDualRegion(target.Region, target.DualRegion) {
		msg := "Provided invalid dual region: " + target.DualRegion
		prepareResponse(w, msg, msg, http.StatusBadRequest)
		return false
	}
	return checkStorageClassIsValid(w, target.StorageClass, body)
}
