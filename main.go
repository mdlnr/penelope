package main

import (
	"context"
	"fmt"
	"os"

	"github.com/golang/glog"
	app "github.com/ottogroup/penelope/cmd"
	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/provider"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/ottogroup/penelope/pkg/tracing"
	"go.opentelemetry.io/otel/trace"
)

func main() {
	bgContext := context.Background()

	appProjectID := os.Getenv(config.GCPProjectId.String())

	targetPrincipalForProjectProvider := provider.NewDefaultImpersonatedTokenConfigProvider()

	gcsClient, err := gcs.NewCloudStorageClient(bgContext, targetPrincipalForProjectProvider, appProjectID)
	if err != nil {
		glog.Errorf("could not create CloudStorageClient: %s", err)
		os.Exit(1)
	}

	args, err := defaultAppArguments(bgContext, gcsClient, targetPrincipalForProjectProvider)
	if err != nil {
		glog.Exitf("configure providers: %s", err)
	}

	var tracerProvider trace.TracerProvider
	if config.EnableTracingEnv.GetBoolOrDefault(false) {
		tracerProvider, err = tracing.NewGCPTracerProvider(bgContext, appProjectID)
		if err != nil {
			glog.Errorf("could not create GCP TracerProvider: %s", err)
			os.Exit(1)
		}
	}

	args.TracerProvider = tracerProvider
	app.Run(args)
}

func defaultAppArguments(ctx context.Context, client gcs.CloudStorageClient, tokenProvider impersonate.TargetPrincipalForProjectProvider) (app.AppStartArguments, error) {
	var args app.AppStartArguments
	var err error
	args.PrincipalProvider, err = provider.NewDefaultUserProvider(ctx, client)
	if err != nil {
		return args, fmt.Errorf("principal provider: %w", err)
	}
	args.SinkGCPProjectProvider, err = provider.NewDefaultGCPBackupProvider(ctx, client)
	if err != nil {
		return args, fmt.Errorf("sink project provider: %w", err)
	}
	args.SourceGCPProjectProvider, err = provider.NewDefaultSourceGCPBackupProvider(ctx, client)
	if err != nil {
		return args, fmt.Errorf("source project provider: %w", err)
	}
	args.TargetPrincipalForProjectProvider = tokenProvider
	args.SecretProvider = secret.NewEnvSecretProvider()
	return args, nil
}
