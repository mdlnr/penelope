package tasks

import (
	"context"
	"flag"
	"os"
	"testing"

	"github.com/ottogroup/penelope/internal/testdb"
	"github.com/ottogroup/penelope/pkg/http/mock"
)

var httpMockHandler *mock.HTTPMockHandler

func TestMain(m *testing.M) {
	os.Setenv("GCP_PROJECT_ID", "local-project")

	os.Setenv("DEFAULT_BUCKET_STORAGE_CLASS", "REGIONAL")
	os.Setenv("CLOUD_SQL_SECRETS_PATH", "path/to/secret")
	os.Setenv("CLOUD_SQL_SECRETS_READING_STRATEGY", "ENV")

	os.Setenv("PENELOPE_USE_DEFAULT_HTTP_CLIENT", "true")
	os.Setenv("PENELOPE_USE_GRPC_WITHOUT_AUTHENTICATION", "true")

	os.Setenv("DEFAULT_PROVIDER_IMPERSONATE_GOOGLE_SERVICE_ACCOUNT", "target-sa@example.de")

	flag.Lookup("logtostderr").Value.Set("true")
	flag.Parse()

	httpMockHandler = mock.NewHTTPMockHandler()
	httpMockHandler.Register(mock.GetBackUpSourceNotFoundForBigQueryMock, mock.GetBackUpSourceNotFoundForCloudStorageMock, mock.TableNotFoundMock, mock.OauthHTTPMock, mock.ImpersonationHTTPMock, mock.RetrieveAccessTokenHTTPMock, mock.TablePartitionQueryHTTPMock, mock.TableInfoHTTPMock, mock.DatasetInfoHTTPMock)
	httpMockHandler.Register(mock.ObjectsExistsHTTPMock, mock.SinkNotExistsHTTPMock, mock.SinkCreatedHTTPpMock, mock.SinkDeletedHTTPMock)
	httpMockHandler.Register(mock.TablePartitionJobHTTPMock, mock.TablePartitionResultHTTPMock, mock.ExtractJobResultOkHTTPMock)
	httpMockHandler.Register(mock.NewMockedHTTPRequest("GET", "/local-kebab-database/"+os.Getenv("CLOUD_SQL_SECRETS_PATH"), mock.SQLPasswordStorageResponse))

	os.Exit(testdb.Run(m, "../../resources/migrations"))
}

type MockImpersonatedTokenConfigProvider struct {
	TargetPrincipal string
	Delegates       []string
	Error           error
}

func (mi *MockImpersonatedTokenConfigProvider) GetTargetPrincipalForProject(context.Context, string) (string, []string, error) {
	return mi.TargetPrincipal, mi.Delegates, mi.Error
}
