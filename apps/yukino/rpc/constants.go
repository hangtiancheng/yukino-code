// Package rpc implements the newline-delimited JSON RPC transport mirroring
// packages/yukino/src/rpc. It is a thin protocol layer over a Host (the SDK
// session facade); framing, dispatch, interactions and bounded transfers live
// here, session semantics live in the Host.
package rpc

const (
	Version               = 1
	MaxLineBytes          = 1024 * 1024
	MaxPendingRequests    = 64
	MaxCommandIDs         = 100000
	OutputDrainTimeoutMS  = 30000
	MaxOutputBytes        = 8 * 1024 * 1024
	InteractionTimeoutMS  = 300000
	InteractionLimit      = 64
	TransferChunkBytes    = 64 * 1024
	TransferMaxBytes      = 64 * 1024 * 1024
	TransferLimit         = 4
	TransferTTLMs         = 300000
	TransferTempPrefix    = "yukino-rpc-transfer-"
	ControlRequestReserve = 8
)

var ControlCommands = map[string]bool{
	"abort_retry":          true,
	"get_state":            true,
	"get_commands":         true,
	"abort":                true,
	"interaction_response": true,
	"cancel_transfer":      true,
}

var Commands = []string{
	"reload", "get_settings", "set_settings", "get_available_models", "cycle_model", "cycle_thinking",
	"set_auto_compaction", "set_auto_retry", "abort_retry", "prompt", "steer", "follow_up",
	"get_queue", "get_queue_modes", "set_queue_mode", "clear_queue", "abort", "get_state", "get_commands",
	"get_messages", "get_entries", "get_tree", "new_session", "switch_session", "resume_session",
	"name_session", "set_metadata", "navigate", "label", "fork", "clone", "import_session", "export_session",
	"export_session_begin", "import_session_begin", "read_transfer_chunk", "write_transfer_chunk",
	"finish_transfer", "cancel_transfer", "get_model", "set_model", "get_thinking", "set_thinking",
	"compact", "bash", "get_retry_state", "get_code_mode", "stop_code_mode", "get_warming_state",
	"stop_warming", "resume_warming", "get_tasks", "stop_task", "get_workflows", "stop_workflow",
	"get_mcp", "mcp_resources", "mcp_templates", "mcp_read", "mcp_register", "mcp_unregister",
	"mcp_connect", "mcp_disconnect", "mcp_login", "mcp_logout", "mcp_exposure", "diagnostics",
	"interaction_response",
}

var commandSet = func() map[string]bool {
	m := make(map[string]bool, len(Commands))
	for _, c := range Commands {
		m[c] = true
	}
	return m
}()
