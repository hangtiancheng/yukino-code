package ui

import (
	"errors"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
)

func (m *Model) Dispose() error {
	code_mode.Shutdown(m.registry)
	var failures []error
	if m.lifeCancel != nil {
		m.lifeCancel()
	}
	if m.modelDiscoveryCancel != nil {
		m.modelDiscoveryCancel()
	}
	m.denyAllInteractions()
	if run := m.userBash; run != nil {
		run.cancel()
		<-run.done
		run.mu.Lock()
		if !run.handled && run.result != nil {
			if err := session.SaveMessage(run.cwd, run.sessionID, userBashRecord(*run.result)); err != nil {
				failures = append(failures, err)
			}
			run.handled = true
		}
		run.mu.Unlock()
	}
	for _, record := range m.pendingBashRecords {
		if err := session.SaveMessage(m.getWorkDir(), m.sessionID, record); err != nil {
			failures = append(failures, err)
		}
	}
	if m.cancelStream != nil {
		m.cancelStream()
	}
	if ch := m.agentCh; ch != nil {
		for event := range ch {
			m.recordInteractionEvent(event)
			if usage, ok := event.(agent.UsageEvent); ok {
				m.totalInput += usage.InputTokens
				m.totalOutput += usage.OutputTokens
				m.totalCacheRead += usage.CacheReadTokens
				m.totalCacheCreation += usage.CacheCreationTokens
			}
		}
	}
	m.endInteractionRun()
	if m.ag != nil && m.ag.Cache != nil {
		m.ag.Cache.Dispose()
	}
	if m.ideCancel != nil {
		m.ideCancel()
	}
	if m.ideConn != nil {
		_ = m.ideConn.Close()
	}
	if m.mcpMgr != nil {
		m.mcpMgr.DisconnectAll()
	}
	if m.teamMgr != nil {
		m.teamMgr.CloseAll()
	}
	m.stopMemoryTasks()
	m.disposeSandbox()
	if m.registry != nil {
		if err := m.registry.Dispose(); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
