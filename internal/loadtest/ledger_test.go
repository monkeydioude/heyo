package loadtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLedgerNumbersMessagesAcrossTopics(t *testing.T) {
	l := NewLedger(3, 64)

	for want := range uint64(5) {
		seq, err := l.Next()
		require.NoError(t, err)
		assert.Equal(t, want, seq)
		assert.Equal(t, want%3, l.Topic(seq))
	}
	assert.Equal(t, uint64(5), l.Issued())
}

func TestLedgerRefusesPastCapacity(t *testing.T) {
	l := NewLedger(1, 64)
	for range 64 {
		_, err := l.Next()
		require.NoError(t, err)
	}

	_, err := l.Next()

	assert.ErrorIs(t, err, ErrLedgerFull)
	assert.Equal(t, uint64(64), l.Issued())
}

func TestMissingCountsAckedMessagesOfTheTopicOnly(t *testing.T) {
	l := NewLedger(2, 64)
	r := l.NewRecord(1)
	for _, seq := range []uint64{1, 2, 3, 5, 7} { // 2 is on topic 0
		l.Ack(seq)
	}
	r.Receive(3)
	r.Receive(9) // received but never acked: not a loss

	assert.Equal(t, uint64(3), l.Missing(r, 0, 10)) // 1, 5, 7
	assert.Equal(t, uint64(2), l.Missing(r, 4, 10)) // 5, 7
	assert.Equal(t, uint64(0), l.Missing(r, 8, 10))
}

func TestRecordCountsDuplicates(t *testing.T) {
	r := NewLedger(1, 64).NewRecord(0)

	assert.False(t, r.Receive(4))
	assert.True(t, r.Receive(4))
	assert.True(t, r.Receive(4))
	assert.Equal(t, uint64(2), r.Duplicates())
}
