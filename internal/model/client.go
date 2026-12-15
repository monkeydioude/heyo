package model

import (
	"errors"
	"sync"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"google.golang.org/grpc"
)

const messageBufferSize = 100

var ErrClientGone = errors.New("client is gone")

// Client model is the representation of a client, in the server's perspective
type Client struct {
	Event          string
	Uuid           string
	Name           string
	SubscribedAt   time.Time
	ResponseSender func(res *rpc.Message) error
	MessageChan    chan *rpc.Message
	done           chan struct{}
	closeOnce      sync.Once
}

func NewClient(event, uuid, name string, subscribedAt time.Time) *Client {
	return &Client{
		Event:        event,
		Uuid:         uuid,
		Name:         name,
		SubscribedAt: subscribedAt,
		MessageChan:  make(chan *rpc.Message, messageBufferSize),
		done:         make(chan struct{}),
	}
}

func (cl *Client) Send(in *rpc.Message) error {
	if in == nil {
		return ErrNilParameter
	}
	if cl.isClosed() {
		return ErrClientGone
	}
	select {
	case cl.MessageChan <- in:
		return nil
	case <-cl.done:
		return ErrClientGone
	}
}

func (cl *Client) Close() {
	cl.closeOnce.Do(func() { close(cl.done) })
}

func (cl *Client) isClosed() bool {
	select {
	case <-cl.done:
		return true
	default:
		return false
	}
}

type ClientFactory struct {
	timeFn func() time.Time
}

func NewFactory() ClientFactory {
	return ClientFactory{
		timeFn: func() time.Time { return time.Now() },
	}
}

func (cf *ClientFactory) NewFromSubscription(
	sub *rpc.Subscriber,
	res grpc.ServerStreamingServer[rpc.Message],
) *Client {
	client := NewClient(sub.Event, sub.ClientId, sub.Name, cf.timeFn())
	client.ResponseSender = res.Send
	return client
}
