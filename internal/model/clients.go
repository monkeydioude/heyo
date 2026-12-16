package model

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/monkeydioude/heyo/pkg/rpc"
)

type Clients struct {
	mu      sync.RWMutex
	byEvent map[string][]*Client
}

var ErrCouldNotAddClient = errors.New("could not add client")
var ErrCouldNotRemoveClient = errors.New("could not remove client")
var ErrNilParameter = errors.New("nil parameter")
var ErrTryReachingUnknownEvent = errors.New("try to reach an unknown event")

func NewClients() *Clients {
	return &Clients{byEvent: make(map[string][]*Client)}
}

func (cls *Clients) Add(client *Client) error {
	if client == nil {
		return errors.Join(ErrCouldNotAddClient, ErrNilParameter)
	}
	cls.mu.Lock()
	defer cls.mu.Unlock()
	cls.byEvent[client.Event] = append(cls.byEvent[client.Event], client)
	return nil
}

func (cls *Clients) Remove(client *Client) error {
	if client == nil {
		return errors.Join(ErrCouldNotRemoveClient, ErrNilParameter)
	}
	cls.mu.Lock()
	defer cls.mu.Unlock()
	clientSlice, ok := cls.byEvent[client.Event]
	if !ok {
		return nil
	}
	cls.byEvent[client.Event] = slices.DeleteFunc(clientSlice, func(cl *Client) bool {
		return cl != nil && cl.Event == client.Event && cl.Uuid == client.Uuid
	})
	return nil
}

func (cls *Clients) TotalLen() int {
	cls.mu.RLock()
	defer cls.mu.RUnlock()
	n := 0
	for _, subs := range cls.byEvent {
		n += len(subs)
	}
	return n
}

func (cls *Clients) Len(event string) int {
	cls.mu.RLock()
	defer cls.mu.RUnlock()
	return len(cls.byEvent[event])
}

func (cls *Clients) Send(in *rpc.Message) error {
	if in == nil {
		return ErrNilParameter
	}
	subscribers, ok := cls.snapshot(in.Event)
	if !ok {
		return fmt.Errorf("%s: %w", in.Event, ErrTryReachingUnknownEvent)
	}
	for _, client := range subscribers {
		// ErrClientGone only means the client left meanwhile: nothing to do.
		_ = client.Send(in)
	}
	return nil
}

func (cls *Clients) snapshot(event string) ([]*Client, bool) {
	cls.mu.RLock()
	defer cls.mu.RUnlock()
	subscribers, ok := cls.byEvent[event]
	return slices.Clone(subscribers), ok
}
