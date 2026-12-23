package loadtest

import (
	"testing"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"github.com/stretchr/testify/assert"
)

func TestWitnessesSpreadOverTheConnections(t *testing.T) {
	cases := map[string]struct {
		topics, witnesses int
	}{
		"one witness per topic":   {topics: 4, witnesses: 1},
		"two witnesses per topic": {topics: 2, witnesses: 2},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var brokers []rpc.BrokerClient
			for _, b := range newFakeBrokers(4) {
				brokers = append(brokers, b)
			}
			cfg := DefaultConfig()
			cfg.Topics, cfg.Witnesses = c.topics, c.witnesses
			r := newRun(cfg, Deps{Brokers: brokers})

			used := map[rpc.BrokerClient]bool{}
			for topic := range c.topics {
				for i := range c.witnesses {
					used[r.witnessBroker(topic, i)] = true
				}
			}

			assert.Len(t, used, 4, "4 witnesses on 4 connections: one each")
		})
	}
}
