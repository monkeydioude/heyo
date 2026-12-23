package loadtest

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"google.golang.org/grpc"
)

var ErrSubscribeTimeout = errors.New("heyo did not open the subscription in time")

// openStream gives up if heyo has not opened the stream within timeout.
// Only the opening is bounded: a context with a deadline would also end
// the open stream after timeout.
func openStream(
	parent context.Context, broker rpc.BrokerClient, subscriber *rpc.Subscriber, timeout time.Duration,
) (grpc.ServerStreamingClient[rpc.Message], context.CancelFunc, error) {
	ctx, cancel := context.WithCancel(parent)
	giveUp := time.AfterFunc(timeout, cancel)

	stream, err := broker.Subscription(ctx, subscriber)

	if !giveUp.Stop() {
		cancel()
		return nil, nil, fmt.Errorf("%w (%s)", ErrSubscribeTimeout, timeout)
	}
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return stream, cancel, nil
}
