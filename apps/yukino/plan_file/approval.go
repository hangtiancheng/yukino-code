package plan_file

const (
	ApprovalDeferred = "Plan approval dismissed. Planning mode is still active."
	ApprovalManual   = "Plan approved. Each edit requires confirmation."
	ApprovalYOLO     = "Plan approved. Entered YOLO mode."
)

var ApprovalOptions = [...]struct{ Choice, Label string }{
	{"manual", "Approve with edit confirmations"},
	{"yolo", "Approve without confirmations"},
	{"feedback", "Request changes"},
	{"defer", "Keep planning"},
}
