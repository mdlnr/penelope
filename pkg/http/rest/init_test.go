package rest

import (
	"flag"
	"os"
	"testing"

	"github.com/ottogroup/penelope/internal/testdb"
	"github.com/ottogroup/penelope/pkg/http/mock"
)

var httpMockHandler *mock.HTTPMockHandler

const defaultProjectID = "gcp-project-id"
const tokenHeaderKey = "X-Goog-IAP-JWT-Assertion"

func TestMain(m *testing.M) {
	os.Setenv("GCP_PROJECT_ID", "local-project")

	os.Setenv("DEFAULT_BUCKET_STORAGE_CLASS", "REGIONAL")
	os.Setenv("CLOUD_SQL_SECRETS_PATH", "path/to/secret1")
	os.Setenv("CLOUD_SQL_SECRETS_READING_STRATEGY", "ENV")

	os.Setenv("PENELOPE_USE_DEFAULT_HTTP_CLIENT", "true")
	os.Setenv("PENELOPE_USE_GRPC_WITHOUT_AUTHENTICATION", "true")
	os.Setenv("TOKEN_HEADER_KEY", tokenHeaderKey)

	os.Setenv("TASKS_VALIDATION_HTTP_HEADER_NAME", "")
	os.Setenv("TASKS_VALIDATION_HTTP_HEADER_VALUE", "")
	os.Setenv("TASKS_VALIDATION_ALLOWED_IP_ADDRESSES", "")

	flag.Lookup("logtostderr").Value.Set("true")
	flag.Parse()

	sqlSecretPath := "/local-kebab-database/" + os.Getenv("CLOUD_SQL_SECRETS_PATH")
	httpMocks := []mock.MockedHTTPRequest{
		mock.ImpersonationHTTPMock, mock.RetrieveAccessTokenHTTPMock,
		mock.DatasetNotFoundInfoHTTPMock, mock.DatasetNotAllowedInfoHTTPMock,
		mock.DatasetInfoHTTPMock, mock.TableInfoHTTPMock,
		mock.SinkNotExistsHTTPMock, mock.SinkCreatedHTTPpMock,
		mock.SinkDeletedHTTPMock, mock.TablePartitionQueryHTTPMock,
		mock.TablePartitionJobHTTPMock, mock.TablePartitionResultHTTPMock,
		mock.ExtractJobResultOkHTTPMock, mock.NewMockedHTTPRequest("GET", sqlSecretPath, mock.SQLPasswordStorageResponse),
	}

	httpMockHandler = mock.NewHTTPMockHandler()
	httpMockHandler.Register(httpMocks...)

	os.Exit(testdb.Run(m, "../../../resources/migrations"))
}
