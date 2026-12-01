package services

import (
	"testing"

	"github.com/gotd/td/tgerr"
	"github.com/stretchr/testify/assert"
)

// TestCanRetryWithAnotherBot guards the rule that a retry is only safe while
// nothing of the request body has been read. Only the channel resolution
// qualifies, so an access error raised later must not trigger a second attempt.
func TestCanRetryWithAnotherBot(t *testing.T) {
	channelInvalid := &tgerr.Error{Code: 400, Message: "CHANNEL_INVALID", Type: "CHANNEL_INVALID"}

	assert.False(t, canRetryWithAnotherBot(nil))
	assert.True(t, canRetryWithAnotherBot(&channelAccessError{err: channelInvalid}))

	assert.False(t, canRetryWithAnotherBot(channelInvalid),
		"an access error outside the channel resolution happens after the body is consumed")

	floodWait := &channelAccessError{err: &tgerr.Error{Code: 420, Type: "FLOOD_WAIT", Argument: 5}}
	assert.False(t, canRetryWithAnotherBot(floodWait),
		"a rate limit describes the moment, not the bot")
}
