package provider

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type sourceReader struct {
	*gcs.MockGcsClient
	calls atomic.Int32
}

func (r *sourceReader) ReadObject(ctx context.Context, bucket, object string) ([]byte, error) {
	r.calls.Add(1)
	return r.MockGcsClient.ReadObject(ctx, bucket, object)
}

func TestSourceProjectsConcurrentRefresh(t *testing.T) {
	t.Setenv(config.DefaultProviderBucketEnv.String(), "metadata")
	t.Setenv(config.DefaultProviderGCPSourceProjectPathEnv.String(), "projects.yaml")
	t.Setenv(config.DefaultProvidersCacheTTLEnv.String(), "5")
	t.Setenv(config.IsProviderLocal.String(), "false")
	reader := &sourceReader{MockGcsClient: &gcs.MockGcsClient{ClientInitialized: true, ObjectContent: []byte("- project: test\n  data_owner: first\n")}}
	provider, err := NewDefaultSourceGCPBackupProvider(t.Context(), reader)
	require.NoError(t, err)
	cache := provider.(*defaultSourceGCPProjectProvider)
	run := func(owner string) {
		var wg sync.WaitGroup
		start := make(chan struct{})
		for range 24 {
			wg.Go(func() {
				<-start
				got, err := provider.GetSourceGCPProject(t.Context(), "test")
				if owner == "" {
					assert.Error(t, err)
					return
				}
				assert.NoError(t, err)
				assert.Equal(t, owner, got.DataOwner)
			})
		}
		close(start)
		wg.Wait()
	}
	run("first")
	require.Equal(t, int32(1), reader.calls.Load())
	last := cache.lastFetch
	cache.refreshDuration = 0
	reader.ObjectContent = []byte("- project: test\n  data_owner: broken\n- project: [invalid]\n")
	run("")
	require.Equal(t, last, cache.lastFetch)
	cache.refreshDuration = time.Hour
	run("first")
	cache.refreshDuration = 0
	reader.ObjectContent = []byte("- project: test\n  data_owner: updated\n")
	run("updated")
}
