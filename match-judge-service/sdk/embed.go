package sdk

import _ "embed"

//go:embed python/abg.py
var pythonSource []byte

// PythonFiles returns the SDK files injected into a Python sandbox workspace.
func PythonFiles() map[string][]byte {
	return map[string][]byte{
		"abg.py": pythonSource,
	}
}
