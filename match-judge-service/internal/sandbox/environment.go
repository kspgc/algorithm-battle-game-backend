package sandbox

import (
	"fmt"
	"math"
	"strings"
	"time"

	"match-judge-service/sdk"

	"github.com/docker/docker/api/types/container"
)

const (
	bytesPerMB          = 1024 * 1024
	nanoCPUsPerCore     = 1_000_000_000
	defaultWorkingDir   = "/workspace"
	defaultBuildTimeout = 10 * time.Second
	rustBuildTimeout    = 20 * time.Second
)

type SandboxEnvironmentConfig struct {
	Name            string
	ImageName       string
	WorkingDir      string
	EntryFileName   string
	SDKFiles        map[string][]byte
	BuildCommand    []string
	BuildTimeout    time.Duration
	RunCommand      []string
	Cmd             []string
	MemoryLimitMB   int64
	CPUQuotaCores   float64
	MaxProcessCount int64
	NetworkDisabled bool
}

var (
	PythonEnvironment = SandboxEnvironmentConfig{
		Name:            "python",
		ImageName:       "abg-sandbox-python:latest",
		WorkingDir:      defaultWorkingDir,
		EntryFileName:   "main.py",
		SDKFiles:        sdk.PythonFiles(),
		RunCommand:      []string{"python3", "main.py"},
		Cmd:             []string{"sleep", "infinity"},
		MemoryLimitMB:   128,
		CPUQuotaCores:   1.0,
		MaxProcessCount: 64,
		NetworkDisabled: true,
	}

	JavaScriptEnvironment = SandboxEnvironmentConfig{
		Name:            "javascript",
		ImageName:       "abg-sandbox-javascript:latest",
		WorkingDir:      defaultWorkingDir,
		EntryFileName:   "main.js",
		SDKFiles:        sdk.JavaScriptFiles(),
		RunCommand:      []string{"node", "main.js"},
		Cmd:             []string{"sleep", "infinity"},
		MemoryLimitMB:   256,
		CPUQuotaCores:   1.0,
		MaxProcessCount: 64,
		NetworkDisabled: true,
	}

	CppEnvironment = SandboxEnvironmentConfig{
		Name:            "cpp",
		ImageName:       "abg-sandbox-cpp:latest",
		WorkingDir:      defaultWorkingDir,
		EntryFileName:   "main.cpp",
		SDKFiles:        sdk.CppFiles(),
		BuildCommand:    []string{"g++", "-std=c++20", "-O2", "-pipe", "-o", "main", "main.cpp"},
		BuildTimeout:    defaultBuildTimeout,
		RunCommand:      []string{"./main"},
		Cmd:             []string{"sleep", "infinity"},
		MemoryLimitMB:   512,
		CPUQuotaCores:   1.0,
		MaxProcessCount: 64,
		NetworkDisabled: true,
	}

	RustEnvironment = SandboxEnvironmentConfig{
		Name:            "rust",
		ImageName:       "abg-sandbox-rust:latest",
		WorkingDir:      defaultWorkingDir,
		EntryFileName:   "main.rs",
		SDKFiles:        sdk.RustFiles(),
		BuildCommand:    []string{"rustc", "--edition=2021", "-O", "-C", "codegen-units=1", "-o", "main", "main.rs"},
		BuildTimeout:    rustBuildTimeout,
		RunCommand:      []string{"./main"},
		Cmd:             []string{"sleep", "infinity"},
		MemoryLimitMB:   1024,
		CPUQuotaCores:   1.0,
		MaxProcessCount: 64,
		NetworkDisabled: true,
	}
)

// BuiltinEnvironments 回傳裁判支援的語言環境設定。
func BuiltinEnvironments() map[string]SandboxEnvironmentConfig {
	return map[string]SandboxEnvironmentConfig{
		PythonEnvironment.Name:     PythonEnvironment,
		JavaScriptEnvironment.Name: JavaScriptEnvironment,
		CppEnvironment.Name:        CppEnvironment,
		RustEnvironment.Name:       RustEnvironment,
	}
}

// IsSupportedLanguage 回傳語言是否為裁判支援的內建環境。
func IsSupportedLanguage(language string) bool {
	_, exists := BuiltinEnvironments()[language]
	return exists
}

func (config SandboxEnvironmentConfig) toDockerConfigs() (*container.Config, *container.HostConfig, error) {
	if err := config.validate(); err != nil {
		return nil, nil, fmt.Errorf("invalid sandbox config: %w", err)
	}

	return config.buildContainerConfig(), config.buildHostConfig(), nil
}

func (config SandboxEnvironmentConfig) validate() error {
	if strings.TrimSpace(config.ImageName) == "" {
		return ErrEmptyImageName
	}
	if config.MemoryLimitMB < 0 || config.MemoryLimitMB > math.MaxInt64/bytesPerMB {
		return fmt.Errorf("%w: got %d", ErrInvalidMemoryLimit, config.MemoryLimitMB)
	}
	if config.CPUQuotaCores < 0 {
		return fmt.Errorf("%w: got %f", ErrInvalidCPUQuota, config.CPUQuotaCores)
	}
	if config.MaxProcessCount < 0 {
		return fmt.Errorf("%w: got %d", ErrInvalidPidsLimit, config.MaxProcessCount)
	}
	return nil
}

func (config SandboxEnvironmentConfig) buildContainerConfig() *container.Config {
	return &container.Config{
		Image:           config.ImageName,
		WorkingDir:      config.resolvedWorkingDir(),
		Cmd:             config.resolvedCmd(),
		NetworkDisabled: config.NetworkDisabled,
		Tty:             false,
	}
}

func (config SandboxEnvironmentConfig) buildHostConfig() *container.HostConfig {
	var resources container.Resources

	if config.MemoryLimitMB > 0 {
		memoryBytes := config.MemoryLimitMB * bytesPerMB
		resources.Memory = memoryBytes
		resources.MemorySwap = memoryBytes
	}
	if config.CPUQuotaCores > 0 {
		resources.NanoCPUs = int64(config.CPUQuotaCores * nanoCPUsPerCore)
	}
	if config.MaxProcessCount > 0 {
		pidsLimit := config.MaxProcessCount
		resources.PidsLimit = &pidsLimit
	}

	hostConfig := &container.HostConfig{
		Resources: resources,
	}

	if config.NetworkDisabled {
		hostConfig.NetworkMode = "none"
	}

	return hostConfig
}

func (config SandboxEnvironmentConfig) resolvedWorkingDir() string {
	if config.WorkingDir == "" {
		return defaultWorkingDir
	}
	return config.WorkingDir
}

func (config SandboxEnvironmentConfig) resolvedCmd() []string {
	if len(config.Cmd) == 0 {
		return []string{"sleep", "infinity"}
	}
	return config.Cmd
}

func (config SandboxEnvironmentConfig) resolvedBuildTimeout() time.Duration {
	if config.BuildTimeout <= 0 {
		return defaultBuildTimeout
	}
	return config.BuildTimeout
}
