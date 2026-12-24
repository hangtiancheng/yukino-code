package js_vm

import "testing"

func TestPreludeEntryPoints(t *testing.T) {
	for name, compile := range map[string]func() ([]byte, error){"CodeMode": preludeBytecode, "Workflow": workflowBytecode, "bridge": bridgeBytecode} {
		t.Run(name, func(t *testing.T) {
			bc, err := compile()
			if err != nil {
				t.Fatal(err)
			}
			vm := newTestVM(t)
			value, err := vm.EvalBytecode(bc)
			if err != nil {
				t.Fatal(err)
			}
			vm.SetProp(vm.global, "entry", value)
			vm.Free(value)
			kind, err := vm.Eval("typeof entry", "<eval>")
			if err != nil {
				t.Fatal(err)
			}
			defer vm.Free(kind)
			if vm.String(kind) != "function" {
				t.Fatalf("expected a callable entry point, got %q", vm.String(kind))
			}
		})
	}
}
