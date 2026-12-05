package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tgdrive/teldrive/internal/cache"
	"github.com/tgdrive/teldrive/pkg/models"
	"github.com/tgdrive/teldrive/pkg/types"
	"go.uber.org/zap"
)

func TestInvalidateFileCacheRemovesRelatedEntries(t *testing.T) {
	ctx := context.Background()
	c := cache.NewCache(ctx, 1<<20, nil, zap.NewNop())
	const fileID = "01a24230-b498-7f9d-a6f7-e2c09620ff46"

	fileKey := cache.KeyFile(fileID)
	messagesKey := cache.KeyFileMessages(fileID)
	locationKey := cache.KeyFileLocation("test-instance", "test-bot", fileID, 100)

	require.NoError(t, c.Set(ctx, fileKey, &models.File{ID: fileID}, 0))
	require.NoError(t, c.Set(ctx, messagesKey, []types.Part{{ID: 100}}, 0))
	require.NoError(t, c.Set(ctx, locationKey, "location", 0))

	service := &apiService{cache: c}
	service.invalidateFileCache(ctx, fileID, true)

	var file models.File
	require.Error(t, c.Get(ctx, fileKey, &file))
	var parts []types.Part
	require.Error(t, c.Get(ctx, messagesKey, &parts))
	var location string
	require.Error(t, c.Get(ctx, locationKey, &location))
}

func TestInvalidateFileCacheKeepsMessagesWithoutParts(t *testing.T) {
	ctx := context.Background()
	c := cache.NewCache(ctx, 1<<20, nil, zap.NewNop())
	const fileID = "01a24230-b498-7f9d-a6f7-e2c09620ff46"

	fileKey := cache.KeyFile(fileID)
	messagesKey := cache.KeyFileMessages(fileID)

	require.NoError(t, c.Set(ctx, fileKey, &models.File{ID: fileID}, 0))
	require.NoError(t, c.Set(ctx, messagesKey, []types.Part{{ID: 100}}, 0))

	service := &apiService{cache: c}
	service.invalidateFileCache(ctx, fileID, false)

	var file models.File
	require.Error(t, c.Get(ctx, fileKey, &file))
	var parts []types.Part
	require.NoError(t, c.Get(ctx, messagesKey, &parts))
}
