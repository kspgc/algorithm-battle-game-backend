package sdk

import _ "embed"

//go:embed python/abg.py
var pythonSource []byte

//go:embed javascript/abg.js
var javascriptSource []byte

// PythonFiles returns the SDK files injected into a Python sandbox workspace.
func PythonFiles() map[string][]byte {
	return map[string][]byte{
		"abg.py": pythonSource,
	}
}

// JavaScriptFiles returns the SDK files injected into a JavaScript sandbox workspace.
func JavaScriptFiles() map[string][]byte {
	return map[string][]byte{
		"abg.js": javascriptSource,
	}
}
