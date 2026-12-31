package sdk

import _ "embed"

//go:embed python/abg.py
var pythonSource []byte

//go:embed javascript/abg.js
var javascriptSource []byte

//go:embed cpp/abg.hpp
var cppSource []byte

//go:embed rust/abg.rs
var rustSource []byte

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

// CppFiles returns the SDK files injected into a C++ sandbox workspace.
func CppFiles() map[string][]byte {
	return map[string][]byte{
		"abg.hpp": cppSource,
	}
}

// RustFiles returns the SDK files injected into a Rust sandbox workspace.
func RustFiles() map[string][]byte {
	return map[string][]byte{
		"abg.rs": rustSource,
	}
}
