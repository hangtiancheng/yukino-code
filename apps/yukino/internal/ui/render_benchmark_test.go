package ui

import (
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func BenchmarkQuestionRender(b *testing.B) {
	m := Model{width: 80, height: 24}
	m.enqueueAsk(tools.AskUserRequest{Questions: []tools.Question{{Text: "Trust project resources?\n/home/user/projects/example\nskills: 4", Options: []tools.QuestionOption{{Label: "once", Description: "Use project resources for this run"}, {Label: "persistent", Description: "Trust these resources until they change"}, {Label: "deny", Description: "Skip project resources"}}}}})
	for b.Loop() {
		m.renderQuestions(23)
	}
}
func BenchmarkLongLineWrap(b *testing.B) {
	text := strings.Repeat("雪abc", 1024)
	for b.Loop() {
		wrapTerminalTextOptions(text, 78, true, false)
	}
}

func BenchmarkStreamDeltas(b *testing.B) {
	for b.Loop() {
		m := Model{flushScheduled: true}
		for range 2048 {
			next, _ := m.handleAgentEvent(agent.StreamText{Text: "1234567890abcdef"})
			m = next
		}
	}
}

func BenchmarkStreamingFrame(b *testing.B) {
	m := Model{width: 80, height: 24, streaming: true}
	m.prepareOutput()
	m.streamBuf.append(strings.Repeat("Some **formatted** text\n\n", 90))
	for b.Loop() {
		m.renderChatContent()
	}
}

func BenchmarkBufferedStream(b *testing.B) {
	ch := make(chan agent.AgentEvent, 2048)
	chunk := agent.AgentEvent(agent.StreamText{Text: "1234567890abcdef"})
	for b.Loop() {
		for range cap(ch) {
			ch <- chunk
		}
		m := Model{flushScheduled: true, agentCh: ch}
		for len(ch) > 0 {
			next, _ := m.handleAgentEvent(<-ch)
			m = next
		}
		if len(m.streamBuf.value) != 32768 {
			b.Fatal(len(m.streamBuf.value))
		}
	}
}

func BenchmarkDraftLayout(b *testing.B) {
	marker, pastes := collapsePaste(strings.Repeat("x", 1001), nil)
	for name, text := range map[string]string{"plain": strings.Repeat("hello world ", 100), "unicode": strings.Repeat("中😁é ", 200), "pastes": strings.Repeat("雪 "+marker+" ", 30)} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				layoutInputRows([]string{text}, 78, pastes)
			}
		})
	}
}
