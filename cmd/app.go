package cmd

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/builder"
	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/http/mcp"
	"github.com/ottogroup/penelope/pkg/http/rest"
	"github.com/ottogroup/penelope/pkg/http/server"
	"github.com/ottogroup/penelope/pkg/processor"
	"github.com/ottogroup/penelope/pkg/provider"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/ottogroup/penelope/pkg/tracing"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

var envKeys = []config.EnvKey{
	config.GCPProjectId,
	config.PgUserEnv,
	config.PgDbEnv,
	config.DefaultBucketStorageClass,
}

// AppStartArguments holds the necessary arguments to start the app
type AppStartArguments struct {
	SourceGCPProjectProvider          provider.SourceGCPProjectProvider
	SinkGCPProjectProvider            provider.SinkGCPProjectProvider
	TargetPrincipalForProjectProvider impersonate.TargetPrincipalForProjectProvider
	SecretProvider                    secret.SecretProvider
	PrincipalProvider                 provider.PrincipalProvider

	// TracerProvider is optional. If nil and PENELOPE_TRACING is true, a vendor-neutral OTLP
	// exporter configured via the standard OTEL_* environment variables is used.
	TracerProvider trace.TracerProvider
}

func (args AppStartArguments) Validate() error {
	switch {
	case args.SourceGCPProjectProvider == nil:
		return fmt.Errorf("SourceGCPProjectProvider is required")
	case args.SinkGCPProjectProvider == nil:
		return fmt.Errorf("SinkGCPProjectProvider is required")
	case args.PrincipalProvider == nil:
		return fmt.Errorf("PrincipalProvider is required")
	case args.TargetPrincipalForProjectProvider == nil:
		return fmt.Errorf("TargetPrincipalForProjectProvider is required")
	case args.SecretProvider == nil:
		return fmt.Errorf("SecretProvider is required")
	}
	return nil
}

// Run penelope app and starts rest api
func Run(args AppStartArguments) {
	if err := args.Validate(); err != nil {
		glog.Exitf("invalid application configuration: %s", err)
	}
	glog.Infoln("Starting penelope...")

	registerTracerProvider(args.TracerProvider)

	flag.Parse()

	if err := flag.Lookup("logtostderr").Value.Set("true"); err != nil {
		glog.Errorf("error on set logtostderr to true: %s", err)
		os.Exit(1)
	}

	validateEnvironmentVariables()

	tokenValidator, err := newTokenValidator()
	if err != nil {
		glog.Errorf("could not create token validator: %s", err)
		os.Exit(1)
	}

	principalRetriever, err := auth.NewPrincipalRetriever(args.PrincipalProvider)
	if err != nil {
		glog.Errorf("could not create principalRetriever: %s", err)
		os.Exit(1)
	}

	authenticationMiddleware, err := auth.NewAuthenticationMiddleware(tokenValidator, principalRetriever)
	if err != nil {
		glog.Errorf("could not create AuthenticationMiddleware: %s", err)
		os.Exit(1)
	}

	api := rest.NewAPI(rest.NewAPIArgs{
		ProcessorBuilder:    createBuilder(args),
		AuthMiddleware:      authenticationMiddleware,
		TokenSourceProvider: args.TargetPrincipalForProjectProvider,
		CredentialsProvider: args.SecretProvider,
	})

	api.Register()

	handler, err := appHandler(api, tokenValidator, args)
	if err != nil {
		glog.Exitf("could not configure MCP: %s", err)
	}
	s := server.CreateServer(handler)

	err = s.Run(nil)

	if err != nil {
		glog.Errorf("error could not start server: %s", err)
		os.Exit(1)
	}
}

// Mount MCP outside the REST router, whose CORS and request logging middleware
// are intended for the UI. Do not initialize extra dependencies when disabled.
func appHandler(api http.Handler, validator auth.TokenValidator, args AppStartArguments) (http.Handler, error) {
	var endpoint http.Handler = http.NotFoundHandler()
	if config.MCPEnabled.GetBoolOrDefault(false) {
		if args.SecretProvider == nil {
			return nil, fmt.Errorf("MCP requires the application's database credential provider")
		}
		if config.PgDebugQueriesEnv.GetBoolOrDefault(false) {
			return nil, fmt.Errorf("disable %s before enabling MCP", config.PgDebugQueriesEnv)
		}
		storage, err := service.NewStorageService(context.Background(), args.SecretProvider)
		if err != nil {
			return nil, err
		}
		endpoint, err = mcp.NewHandler(config.MCPHost.GetOrDefault(""), config.MCPPreviews.GetBoolOrDefault(false),
			validator, args.PrincipalProvider, repository.NewInspection(storage.DB()))
		if err != nil {
			return nil, err
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mcp" {
			endpoint.ServeHTTP(w, r)
			return
		}
		api.ServeHTTP(w, r)
	}), nil
}

func validateEnvironmentVariables() {
	for _, envKey := range envKeys {
		if !envKey.Exist() {
			glog.Errorf("error environment variable %s is not set", envKey)
			os.Exit(1)
		}
	}
}

func createBuilder(provider AppStartArguments) *builder.ProcessorBuilder {
	return builder.NewProcessorBuilder(
		processor.NewCreatingProcessorFactory(provider.SinkGCPProjectProvider, provider.TargetPrincipalForProjectProvider, provider.SecretProvider, provider.SourceGCPProjectProvider),
		processor.NewGettingProcessorFactory(provider.TargetPrincipalForProjectProvider, provider.SecretProvider, provider.SourceGCPProjectProvider),
		processor.NewListingProcessorFactory(provider.TargetPrincipalForProjectProvider, provider.SecretProvider, provider.SourceGCPProjectProvider),
		processor.NewHealthProcessorFactory(provider.SecretProvider),
		processor.NewUpdatingProcessorFactory(provider.TargetPrincipalForProjectProvider, provider.SecretProvider),
		processor.NewRestoringProcessorFactory(provider.TargetPrincipalForProjectProvider, provider.SecretProvider),
		processor.NewCalculatingProcessorFactory(provider.SinkGCPProjectProvider, provider.TargetPrincipalForProjectProvider),
		processor.NewComplianceProcessorFactory(provider.TargetPrincipalForProjectProvider, provider.SinkGCPProjectProvider),
		processor.NewBucketListingProcessorFactory(provider.SinkGCPProjectProvider, provider.TargetPrincipalForProjectProvider),
		processor.NewDatasetListingProcessorFactory(provider.SinkGCPProjectProvider, provider.TargetPrincipalForProjectProvider),
		processor.NewConfigRegionsProcessorFactory(),
		processor.NewConfigStorageClassesProcessorFactory(),
		processor.NewSourceProjectGetProcessorFactory(provider.SourceGCPProjectProvider, provider.TargetPrincipalForProjectProvider),
		processor.NewTrashcanCleanUpProcessorFactory(provider.TargetPrincipalForProjectProvider, provider.SecretProvider),
	)
}

func registerTracerProvider(tp trace.TracerProvider) {
	if tp != nil {
		otel.SetTracerProvider(tp)
		return
	}

	if !config.EnableTracingEnv.GetBoolOrDefault(false) {
		return
	}

	otlpProvider, err := tracing.NewOTLPTracerProvider(context.Background())
	if err != nil {
		log.Fatalf("Failed to create tracer provider: %v", err)
	}
	otel.SetTracerProvider(otlpProvider)
}

func newTokenValidator() (auth.TokenValidator, error) {
	if config.DevMode.GetBoolOrDefault(false) {
		return auth.NewEmptyTokenValidator(), nil
	}

	requiredEnvs := []config.EnvKey{config.TokenHeaderKey, config.AppJwtAudienceEnv}
	var missingEnvs []config.EnvKey
	for _, env := range requiredEnvs {
		if !env.Exist() {
			missingEnvs = append(missingEnvs, env)
		}
	}

	if len(missingEnvs) > 0 {
		return nil, fmt.Errorf("required environment variables are missing: %s", requiredEnvs)
	}

	keyForTokenHeader := config.TokenHeaderKey.MustGet()
	appJwtAudience := config.AppJwtAudienceEnv.MustGet()

	tokenValidator, err := auth.NewTokenValidator(keyForTokenHeader, appJwtAudience)
	if err != nil {
		return nil, fmt.Errorf("could not create jwtTokenValidator: %s", err)
	}
	return tokenValidator, nil
}
