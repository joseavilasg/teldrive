package tgc

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/gotd/td/tgerr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tgdrive/teldrive/internal/cache"
)

func TestBotAccessBlockAndUnblock(t *testing.T) {
	ctx := context.Background()
	access := newBotAccess(cache.NewMemoryCache(1*1024*1024), time.Minute)

	require.False(t, access.Blocked(ctx, "123", 456))
	assert.False(t, access.Unblock(ctx, "123", 456), "nothing to clear on a pair without a mark")

	access.Block(ctx, "123", 456)
	assert.True(t, access.Blocked(ctx, "123", 456))
	assert.False(t, access.Blocked(ctx, "123", 789), "the mark belongs to one channel")
	assert.False(t, access.Blocked(ctx, "999", 456), "the mark belongs to one bot")

	assert.True(t, access.Unblock(ctx, "123", 456))
	assert.False(t, access.Blocked(ctx, "123", 456))
}

func TestBotAccessExpires(t *testing.T) {
	ctx := context.Background()
	access := newBotAccess(cache.NewMemoryCache(1*1024*1024), time.Second)

	access.Block(ctx, "123", 456)
	require.True(t, access.Blocked(ctx, "123", 456))

	time.Sleep(1100 * time.Millisecond)
	assert.False(t, access.Blocked(ctx, "123", 456))
}

func TestBotAccessAllowedBots(t *testing.T) {
	ctx := context.Background()
	access := newBotAccess(cache.NewMemoryCache(1*1024*1024), time.Minute)
	bots := []string{"1:aaa", "2:bbb", "3:ccc"}

	access.Block(ctx, "2", 10)

	allowed, indexes := access.AllowedBots(ctx, 10, bots)
	assert.Equal(t, []string{"1:aaa", "3:ccc"}, allowed)
	assert.Equal(t, []int{0, 2}, indexes, "indexes keep the position in the original list")

	// With every bot blocked the full list comes back, so a wrong mark never
	// stops the rotation.
	access.Block(ctx, "1", 10)
	access.Block(ctx, "3", 10)

	allowed, indexes = access.AllowedBots(ctx, 10, bots)
	assert.Equal(t, bots, allowed)
	assert.Equal(t, []int{0, 1, 2}, indexes)
}

func TestBotIDFromToken(t *testing.T) {
	assert.Equal(t, "12345", BotIDFromToken("12345:AAH-secret"))
	assert.Equal(t, "12345", BotIDFromToken("12345"))
	assert.Equal(t, "", BotIDFromToken(""))
}

func TestIsBotChannelAccessError(t *testing.T) {
	channelInvalid := &tgerr.Error{Code: 400, Message: "CHANNEL_INVALID", Type: "CHANNEL_INVALID"}

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"channel invalid", channelInvalid, true},
		{"wrapped channel invalid", fmt.Errorf("retry middleware skip: %w", channelInvalid), true},
		{"text only message", errors.New("rpc error code 400: CHANNEL_INVALID"), true},
		{"chat write forbidden", &tgerr.Error{Code: 403, Type: "CHAT_WRITE_FORBIDDEN"}, true},
		{"flood wait", &tgerr.Error{Code: 420, Type: "FLOOD_WAIT", Argument: 5}, false},
		{"network error", errors.New("connection dead"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, IsBotChannelAccessError(tt.err))
		})
	}
}
