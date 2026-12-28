package repository

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefaultSourceMetadataJobRepository_Add_Simple(t *testing.T) {
	metadata := []SourceMetadata{
		{
			ID:             1,
			BackupID:       "",
			Source:         "",
			SourceChecksum: "",
			Operation:      "",
		},
	}

	jobs := []Job{
		{
			ID:           "123",
			BackupID:     "",
			Type:         "",
			Status:       NotScheduled,
			Source:       "",
			ForeignJobID: ForeignJobID{},
			EntityAudit:  EntityAudit{},
		},
	}

	sourceMetadataJob := SourceMetadataJob{
		SourceMetadataID: 1,
		JobId:            "123",
	}

	err := testAdd(t, metadata, jobs, &sourceMetadataJob)
	assert.NoError(t, err)
}

func TestDefaultSourceMetadataJobRepository_Add_UnknownJob(t *testing.T) {
	metadata := []SourceMetadata{
		{
			ID:             1,
			BackupID:       "",
			Source:         "",
			SourceChecksum: "",
			Operation:      "",
		},
	}

	var jobs []Job

	sourceMetadataJob := SourceMetadataJob{
		SourceMetadataID: 1,
		JobId:            "123",
	}

	err := testAdd(t, metadata, jobs, &sourceMetadataJob)
	assert.Error(t, err)
}

func TestDefaultSourceMetadataJobRepository_Add_UnknownSourceMetadata(t *testing.T) {
	var metadata []SourceMetadata

	jobs := []Job{
		{
			ID:           "123",
			BackupID:     "",
			Type:         "",
			Status:       NotScheduled,
			Source:       "",
			ForeignJobID: ForeignJobID{},
			EntityAudit:  EntityAudit{},
		},
	}

	sourceMetadataJob := SourceMetadataJob{
		SourceMetadataID: 1,
		JobId:            "123",
	}

	err := testAdd(t, metadata, jobs, &sourceMetadataJob)
	assert.Error(t, err)
}

func testAdd(t *testing.T, metadata []SourceMetadata, jobs []Job, sourceMetadataJob *SourceMetadataJob) error {
	ctx, storageService := prepareTest(t)
	err := setDatabase(storageService, []Backup{}, jobs, metadata, []SourceMetadataJob{})
	assert.NoError(t, err)

	repository := &DefaultSourceMetadataJobRepository{storageService: storageService}
	err = repository.Add(ctx, sourceMetadataJob.SourceMetadataID, sourceMetadataJob.JobId)
	return err
}
