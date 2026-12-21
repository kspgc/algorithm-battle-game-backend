package sandbox

import "errors"

var (
	ErrPoolClosed          = errors.New("sandbox pool is closed")
	ErrInvalidPoolSize     = errors.New("pool size must be greater than 0")
	ErrEmptyImageName      = errors.New("image name cannot be empty")
	ErrInvalidMemoryLimit  = errors.New("memory limit must be greater than or equal to 0")
	ErrInvalidCPUQuota     = errors.New("cpu quota must be greater than or equal to 0")
	ErrInvalidPidsLimit    = errors.New("max process count must be greater than or equal to 0")
	ErrUnsupportedLanguage = errors.New("unsupported language")
)
