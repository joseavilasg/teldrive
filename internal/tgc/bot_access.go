package tgc

import (
	"context"
	"strings"
	"time"

	"github.com/gotd/td/tgerr"
	"github.com/tgdrive/teldrive/internal/cache"
	"github.com/tgdrive/teldrive/internal/logging"
	"go.uber.org/zap"
)

// botChannelBlockTTL is how long a bot stays out of the rotation for one
// channel after an access error. A blocked pair costs one wasted request when
// it expires and the retry absorbs it, so the TTL only sets how fast a fixed
// bot returns to the rotation.
const botChannelBlockTTL = 30 * time.Minute

// accessErrors lists the RPC errors that mean the bot cannot read or write the
// channel itself. Errors outside this list, such as timeouts or FLOOD_WAIT,
// describe the connection or the moment and must not block a bot.
var accessErrors = []string{
	"CHANNEL_INVALID",
	"CHANNEL_PRIVATE",
	"CHAT_WRITE_FORBIDDEN",
	"CHAT_ADMIN_REQUIRED",
	"USER_BANNED_IN_CHANNEL",
}

// BotAccess remembers which bots cannot reach which channel.
type BotAccess struct {
	cache cache.Cacher
	ttl   time.Duration
}

// NewBotAccess creates a BotAccess backed by the server cache.
func NewBotAccess(c cache.Cacher) *BotAccess {
	return newBotAccess(c, botChannelBlockTTL)
}

func newBotAccess(c cache.Cacher, ttl time.Duration) *BotAccess {
	return &BotAccess{cache: c, ttl: ttl}
}

// BotIDFromToken returns the bot identifier carried by a bot token, the part
// before the colon. The same value keys the stored Telegram session.
func BotIDFromToken(token string) string {
	if i := strings.IndexByte(token, ':'); i > 0 {
		return token[:i]
	}
	return token
}

// Blocked reports whether the pair bot/channel is marked as unreachable.
func (b *BotAccess) Blocked(ctx context.Context, botID string, channelID int64) bool {
	if b == nil || b.cache == nil || botID == "" || channelID == 0 {
		return false
	}
	var v int64
	return b.cache.Get(ctx, cache.KeyBotChannel(botID, channelID), &v) == nil
}

// Block marks the pair bot/channel as unreachable for the TTL.
func (b *BotAccess) Block(ctx context.Context, botID string, channelID int64) {
	if b == nil || b.cache == nil || botID == "" || channelID == 0 {
		return
	}
	if err := b.cache.Set(ctx, cache.KeyBotChannel(botID, channelID), int64(1), b.ttl); err != nil {
		logging.Component("TG").Warn("bot.channel_block_write_failed",
			zap.String("bot", botID),
			zap.Int64("channel_id", channelID),
			zap.Error(err))
		return
	}
	logging.Component("TG").Debug("bot.channel_blocked",
		zap.String("bot", botID),
		zap.Int64("channel_id", channelID),
		zap.Duration("ttl", b.ttl))
}

// Unblock clears the mark and reports whether one existed, so a normal request
// does not log anything.
func (b *BotAccess) Unblock(ctx context.Context, botID string, channelID int64) bool {
	if b == nil || b.cache == nil || botID == "" || channelID == 0 {
		return false
	}
	if !b.Blocked(ctx, botID, channelID) {
		return false
	}
	if err := b.cache.Delete(ctx, cache.KeyBotChannel(botID, channelID)); err != nil {
		logging.Component("TG").Warn("bot.channel_unblock_failed",
			zap.String("bot", botID),
			zap.Int64("channel_id", channelID),
			zap.Error(err))
		return false
	}
	logging.Component("TG").Debug("bot.channel_unblocked",
		zap.String("bot", botID),
		zap.Int64("channel_id", channelID))
	return true
}

// AllowedBots returns the bots that can be used for a channel together with
// their position in the original list. When every bot is blocked it returns the
// full list: a wrong mark must never stop the rotation, and an attempt with the
// real error is better than refusing to work.
func (b *BotAccess) AllowedBots(ctx context.Context, channelID int64, bots []string) (allowed []string, indexes []int) {
	if len(bots) == 0 {
		return nil, nil
	}
	allowed = make([]string, 0, len(bots))
	indexes = make([]int, 0, len(bots))
	for i, token := range bots {
		if b.Blocked(ctx, BotIDFromToken(token), channelID) {
			continue
		}
		allowed = append(allowed, token)
		indexes = append(indexes, i)
	}
	if len(allowed) == 0 {
		allowed = make([]string, len(bots))
		copy(allowed, bots)
		indexes = indexes[:0]
		for i := range bots {
			indexes = append(indexes, i)
		}
		logging.Component("TG").Debug("bot.rotation_all_blocked",
			zap.Int64("channel_id", channelID),
			zap.Int("bots", len(bots)))
	}
	return allowed, indexes
}

// IsBotChannelAccessError reports whether err means the bot cannot reach the
// channel. Wrapped errors are unwrapped, and the message is checked as a last
// resort because the retry middleware prefixes some RPC errors as plain text.
func IsBotChannelAccessError(err error) bool {
	if err == nil {
		return false
	}
	if tgerr.Is(err, accessErrors...) {
		return true
	}
	msg := err.Error()
	for _, name := range accessErrors {
		if strings.Contains(msg, name) {
			return true
		}
	}
	return false
}
