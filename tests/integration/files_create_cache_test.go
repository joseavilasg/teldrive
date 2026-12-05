package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tgdrive/teldrive/internal/api"
	"github.com/tgdrive/teldrive/internal/auth"
	"github.com/tgdrive/teldrive/internal/cache"
	"github.com/tgdrive/teldrive/internal/config"
	"github.com/tgdrive/teldrive/pkg/models"
	"github.com/tgdrive/teldrive/pkg/types"
	"gorm.io/gorm/clause"
)

// TestFilesCreateInvalidatesFileCache covers a replaced file. FilesCreate
// upserts by name and keeps the row ID, so a cached copy of the previous size
// would make FilesStream parse ranges against the old length.
func TestFilesCreateInvalidatesFileCache(t *testing.T) {
	if testDB == nil {
		t.Fatal("DB not initialized")
	}

	require.NoError(t, createDummyUser(testDB))
	token, err := createSession(testDB)
	require.NoError(t, err)

	service, c := newTestApiServiceWithCache(testDB)
	ctx := context.Background()
	security := auth.NewSecurityHandler(testDB, c, &config.JWTConfig{Secret: testJWTSecret})
	ctx, err = security.HandleBearerAuth(ctx, "FilesCreate", api.BearerAuth{Token: token})
	require.NoError(t, err)

	suffix := time.Now().UnixNano()
	folder, err := service.FilesCreate(ctx, &api.File{
		Name: fmt.Sprintf("cache-folder-%d", suffix),
		Type: api.FileTypeFolder,
		Path: api.NewOptString("/"),
	})
	require.NoError(t, err)

	channelID := int64(999999)
	require.NoError(t, testDB.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.Channel{
		UserId:      testUserID,
		ChannelId:   channelID,
		ChannelName: "Cache Test Channel",
		Selected:    true,
	}).Error)

	fileName := fmt.Sprintf("cache-file-%d.wav", suffix)
	oldSize := int64(1024)
	oldFile, err := service.FilesCreate(ctx, &api.File{
		Name:      fileName,
		Type:      api.FileTypeFile,
		Size:      api.NewOptInt64(oldSize),
		MimeType:  api.NewOptString("audio/wav"),
		ParentId:  api.NewOptString(folder.ID.Value),
		ChannelId: api.NewOptInt64(channelID),
		Parts:     []api.Part{{ID: 100}},
	})
	require.NoError(t, err)
	fileID := oldFile.ID.Value

	fileKey := cache.KeyFile(fileID)
	messagesKey := cache.KeyFileMessages(fileID)
	locationKey := cache.KeyFileLocation("test-instance", "test-bot", fileID, 100)
	require.NoError(t, c.Set(ctx, fileKey, &models.File{ID: fileID, Size: &oldSize}, 0))
	require.NoError(t, c.Set(ctx, messagesKey, []types.Part{{ID: 100, Size: oldSize}}, 0))
	require.NoError(t, c.Set(ctx, locationKey, "location", 0))

	newSize := int64(2048)
	updated, err := service.FilesCreate(ctx, &api.File{
		Name:      fileName,
		Type:      api.FileTypeFile,
		Size:      api.NewOptInt64(newSize),
		MimeType:  api.NewOptString("audio/wav"),
		ParentId:  api.NewOptString(folder.ID.Value),
		ChannelId: api.NewOptInt64(channelID),
		Parts:     []api.Part{{ID: 200}},
	})
	require.NoError(t, err)
	require.Equal(t, fileID, updated.ID.Value)

	var file models.File
	require.Error(t, c.Get(ctx, fileKey, &file))
	var parts []types.Part
	require.Error(t, c.Get(ctx, messagesKey, &parts))
	var location string
	require.Error(t, c.Get(ctx, locationKey, &location))
}
