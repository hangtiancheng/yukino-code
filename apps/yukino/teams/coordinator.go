package teams

// CoordinatorAllowedTools mirrors COORDINATOR_ALLOWED_TOOLS: the Leader's
// toolset is narrowed to pure orchestration in CoordinatorMode. Read/search/shell
// tools are excluded so large volumes of content cannot flood the Leader's
// context; such work is delegated to teammates.
var CoordinatorAllowedTools = map[string]bool{
	"Workflow":        true,
	"Goal":            true,
	"Agent":           true,
	"SendMessage":     true,
	"TaskStop":        true,
	"SyntheticOutput": true,
	"TeamCreate":      true,
	"TeamDelete":      true,
	"TeamList":        true,
	"TodoWrite":       true,
}

func IsCoordinatorTool(name string) bool {
	return CoordinatorAllowedTools[name]
}

func (tm *TeamManager) SetCoordinatorMode(enabled bool) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.coordinatorMode = enabled
	for _, team := range tm.teams {
		team.mu.Lock()
		team.RequiresLeaderPlanApproval = enabled
		team.mu.Unlock()
	}
}

func (tm *TeamManager) CoordinatorEnabled() bool {
	if tm == nil {
		return false
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.coordinatorMode
}

func (tm *TeamManager) canReviewPlans() bool {
	if tm == nil {
		return false
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.coordinatorMode {
		return true
	}
	for _, team := range tm.teams {
		team.mu.Lock()
		for _, member := range team.Members {
			if member.Active && member.PendingPlan != nil && member.Checker != nil && member.Checker.RequiresLeaderPlanApproval {
				team.mu.Unlock()
				return true
			}
		}
		team.mu.Unlock()
	}
	return false
}

func (tm *TeamManager) CoordinatorActive() bool {
	if tm == nil {
		return false
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.coordinatorMode && len(tm.teams) > 0
}

func (tm *TeamManager) CoordinatorToolFilter(allow func(string) bool) func(string) bool {
	if tm == nil {
		return allow
	}
	return func(name string) bool {
		return (IsCoordinatorTool(name) || !tm.CoordinatorActive()) && (allow == nil || allow(name))
	}
}
