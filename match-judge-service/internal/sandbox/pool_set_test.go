package sandbox

import (
	"context"
	"slices"
	"testing"
)

func TestNewPoolSetWarmsEveryLanguage(t *testing.T) {
	lifecycle := &fakeDockerLifecycle{}
	dockerClient := newFakeDockerLifecycleClient(t, lifecycle)
	environments := map[string]SandboxEnvironmentConfig{
		"alpha": {Name: "alpha", ImageName: "alpha-image"},
		"beta":  {Name: "beta", ImageName: "beta-image"},
	}

	poolSet, actualError := NewPoolSet(context.Background(), dockerClient, environments, 1)

	assertNoError(t, actualError)
	assertIntegerEquals(t, 2, lifecycle.createCountSnapshot())
	assertIntegerEquals(t, 2, len(lifecycle.startedIdentifierSnapshot()))

	acquiredSandbox, actualError := poolSet.Acquire(context.Background(), "alpha")
	assertNoError(t, actualError)
	assertBooleanEquals(t, true, acquiredSandbox != nil)
	assertBooleanEquals(t, true, acquiredSandbox.owner == poolSet.pools["alpha"])

	_, unsupportedError := poolSet.Acquire(context.Background(), "typescript")
	assertErrorIs(t, ErrUnsupportedLanguage, unsupportedError)

	poolSet.Release(acquiredSandbox)
	replacementSandbox := receiveSandboxFromIdle(t, poolSet.pools["alpha"])
	assertBooleanEquals(t, true, replacementSandbox != nil)

	closeError := poolSet.Close(context.Background())
	assertNoError(t, closeError)

	removedIdentifiers := lifecycle.removedIdentifierSnapshot()
	assertIntegerEquals(t, 3, len(removedIdentifiers))
	assertBooleanEquals(t, true, slices.Contains(removedIdentifiers, "container-1"))
	assertBooleanEquals(t, true, slices.Contains(removedIdentifiers, "container-2"))
	assertBooleanEquals(t, true, slices.Contains(removedIdentifiers, "container-3"))
}

func TestNewPoolSetCleansUpWhenLanguageWarmupFails(t *testing.T) {
	lifecycle := &fakeDockerLifecycle{createStatusCode: 500}
	dockerClient := newFakeDockerLifecycleClient(t, lifecycle)
	environments := map[string]SandboxEnvironmentConfig{
		"alpha": {Name: "alpha", ImageName: "alpha-image"},
	}

	poolSet, actualError := NewPoolSet(context.Background(), dockerClient, environments, 1)

	assertBooleanEquals(t, true, poolSet == nil)
	assertErrorContains(t, actualError, "create alpha pool")
}
