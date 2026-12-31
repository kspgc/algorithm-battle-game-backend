package sandbox

import (
	"strings"
	"testing"
)

func TestBuiltinEnvironments(t *testing.T) {
	environments := BuiltinEnvironments()

	assertIntegerEquals(t, 4, len(environments))
	for _, language := range []string{"python", "javascript", "cpp", "rust"} {
		environment, exists := environments[language]
		assertBooleanEquals(t, true, exists)
		assertStringEquals(t, language, environment.Name)
		assertIntegerEquals(t, 1_000_000_000, int(environment.CPUQuotaCores*nanoCPUsPerCore))
		assertBooleanEquals(t, true, environment.NetworkDisabled)
	}

	assertStringEquals(t, "abg-sandbox-python:latest", environments["python"].ImageName)
	assertStringEquals(t, "main.py", environments["python"].EntryFileName)
	assertStringSliceEquals(t, []string{"python3", "main.py"}, environments["python"].RunCommand)
	assertIntegerEquals(t, 128, int(environments["python"].MemoryLimitMB))
	assertBooleanEquals(t, true, len(environments["python"].BuildCommand) == 0)
	pythonSDKSource, hasPythonSDK := environments["python"].SDKFiles["abg.py"]
	assertBooleanEquals(t, true, hasPythonSDK)
	assertBooleanEquals(t, true, strings.Contains(string(pythonSDKSource), "class Bot:"))
	assertIntegerEquals(t, 1, len(environments["python"].SDKFiles))

	assertStringEquals(t, "abg-sandbox-javascript:latest", environments["javascript"].ImageName)
	assertStringEquals(t, "main.js", environments["javascript"].EntryFileName)
	assertStringSliceEquals(t, []string{"node", "main.js"}, environments["javascript"].RunCommand)
	assertIntegerEquals(t, 256, int(environments["javascript"].MemoryLimitMB))
	assertBooleanEquals(t, true, len(environments["javascript"].BuildCommand) == 0)
	javascriptSDKSource, hasJavaScriptSDK := environments["javascript"].SDKFiles["abg.js"]
	assertBooleanEquals(t, true, hasJavaScriptSDK)
	assertBooleanEquals(t, true, strings.Contains(string(javascriptSDKSource), "class Bot"))
	assertIntegerEquals(t, 1, len(environments["javascript"].SDKFiles))

	cppEnvironment := environments["cpp"]
	assertStringEquals(t, "abg-sandbox-cpp:latest", cppEnvironment.ImageName)
	assertStringEquals(t, "main.cpp", cppEnvironment.EntryFileName)
	assertStringSliceEquals(t, []string{"g++", "-std=c++20", "-O2", "-pipe", "-o", "main", "main.cpp"}, cppEnvironment.BuildCommand)
	assertStringSliceEquals(t, []string{"./main"}, cppEnvironment.RunCommand)
	assertIntegerEquals(t, 512, int(cppEnvironment.MemoryLimitMB))
	assertBooleanEquals(t, true, cppEnvironment.BuildTimeout > 0)
	cppSDKSource, hasCppSDK := cppEnvironment.SDKFiles["abg.hpp"]
	assertBooleanEquals(t, true, hasCppSDK)
	assertBooleanEquals(t, true, strings.Contains(string(cppSDKSource), "class Bot"))
	assertIntegerEquals(t, 1, len(cppEnvironment.SDKFiles))

	rustEnvironment := environments["rust"]
	assertStringEquals(t, "abg-sandbox-rust:latest", rustEnvironment.ImageName)
	assertStringEquals(t, "main.rs", rustEnvironment.EntryFileName)
	assertStringSliceEquals(t, []string{"rustc", "--edition=2021", "-O", "-C", "codegen-units=1", "-o", "main", "main.rs"}, rustEnvironment.BuildCommand)
	assertStringSliceEquals(t, []string{"./main"}, rustEnvironment.RunCommand)
	assertIntegerEquals(t, 1024, int(rustEnvironment.MemoryLimitMB))
	assertBooleanEquals(t, true, rustEnvironment.BuildTimeout > 0)
	rustSDKSource, hasRustSDK := rustEnvironment.SDKFiles["abg.rs"]
	assertBooleanEquals(t, true, hasRustSDK)
	assertBooleanEquals(t, true, strings.Contains(string(rustSDKSource), "pub trait Bot"))
	assertBooleanEquals(t, true, strings.Contains(string(rustSDKSource), "decode_weights_f32"))
	assertIntegerEquals(t, 1, len(rustEnvironment.SDKFiles))
}

func TestIsSupportedLanguage(t *testing.T) {
	for _, language := range []string{"python", "javascript", "cpp", "rust"} {
		assertBooleanEquals(t, true, IsSupportedLanguage(language))
	}
	for _, language := range []string{"typescript", "python ", "", "Python", "js"} {
		assertBooleanEquals(t, false, IsSupportedLanguage(language))
	}
}

func TestBuiltinEnvironmentKeysMatchNames(t *testing.T) {
	for language, environment := range BuiltinEnvironments() {
		assertStringEquals(t, language, environment.Name)
	}
}
