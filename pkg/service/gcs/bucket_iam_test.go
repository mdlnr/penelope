package gcs

import (
	"cloud.google.com/go/iam"
	"cloud.google.com/go/iam/apiv1/iampb"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestTransferIAMGrantsPreserveOtherMembersAndAreIdempotent(t *testing.T) {
	current := &iam.Policy3{Bindings: []*iampb.Binding{
		{Role: "roles/storage.legacyBucketReader", Members: []string{"user:other@example.org"}},
		{Role: "roles/storage.objectViewer", Members: []string{"user:viewer@example.org"}},
	}}
	required := &iam.Policy{}
	required.Add("serviceAccount:transfer", "roles/storage.legacyBucketReader")
	required.Add("serviceAccount:transfer", "roles/storage.legacyBucketWriter")
	require.True(t, mergeBucketGrants(current, required))
	require.False(t, mergeBucketGrants(current, required))
	require.Len(t, current.Bindings, 3)
	require.ElementsMatch(t, []string{"user:other@example.org", "serviceAccount:transfer"}, current.Bindings[0].Members)
	require.Equal(t, []string{"user:viewer@example.org"}, current.Bindings[1].Members)
}
