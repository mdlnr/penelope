package actions

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/ottogroup/penelope/pkg/builder"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"go.opentelemetry.io/otel"
)

type CalculateBackupHandler struct {
	processorBuilder *builder.ProcessorBuilder
}

func NewCalculateBackupHandler(processorBuilder *builder.ProcessorBuilder) *CalculateBackupHandler {
	return &CalculateBackupHandler{processorBuilder: processorBuilder}
}

// ServeHTTP will handle Calculating operation
func (dl *CalculateBackupHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("").Start(r.Context(), "CalculateBackupHandler.ServeHTTP")
	defer span.End()

	bodyBytes, err := io.ReadAll(r.Body)
	if !checkRequestBodyIsValid(w, err) {
		return
	}

	var request requestobjects.CalculateRequest
	err = json.Unmarshal(bodyBytes, &request)
	body := string(bodyBytes)
	if !checkParsingBodyIsValid(w, err, body) {
		return
	}
	if !validateBackupOptions(w, request.CreateRequest, body) {
		return
	}

	handleRequestByProcessor(ctx, w, r, request, http.StatusOK, dl.processorBuilder.ProcessorForCalculating)
}
