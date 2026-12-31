package remote

import (
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
)

func BenchmarkRemoteStream(b *testing.B) {
	s := newPendingServer()
	chunk := agent.AgentEvent(agent.StreamText{Text: "1234567890abcdef"})
	for b.Loop() {
		ch := make(chan agent.AgentEvent, 2049)
		for range 2048 {
			ch <- chunk
		}
		ch <- agent.TurnComplete{}
		close(ch)
		s.agentCh = ch
		s.consumeAgentEvents()
	}
}
