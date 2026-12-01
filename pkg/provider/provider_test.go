package provider

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/cyberark/summon/pkg/secretsyml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultPortableProviderPath(t *testing.T) {
	// CAVEAT: only works if no default installation within the test
	// environment exists! getDefaultProvider falls back to portable
	// only if no global install is found

	// GetDefaultPath() now tests that the directory exists, so we have to
	// create it for this test to pass.

	exec, _ := os.Executable()
	execDir := filepath.Dir(exec)
	dir := filepath.Join(execDir, "Providers")

	err := os.MkdirAll(dir, os.ModePerm)
	if err != nil {
		// Handle the error
		fmt.Printf("TestDefaultPortableProviderPath: Error creating directory: %s\n", err.Error())
		return
	}
	defer os.RemoveAll(dir)

	defaultPath, err := GetDefaultPath()
	assert.Nil(t, err)
	assert.EqualValues(t, dir, defaultPath)
}

func TestDefaultPortableLibProviderPath(t *testing.T) {
	// This is the case for homebrew installations
	exec, _ := os.Executable()
	execDir := filepath.Dir(exec)
	baseDir := filepath.Dir(execDir)
	dir := filepath.Join(baseDir, "lib", "summon")

	err := os.MkdirAll(dir, os.ModePerm)
	if err != nil {
		// Handle the error
		fmt.Printf("TestDefaultPortableLibProviderPath: Error creating directory: %s\n", err.Error())
		return
	}
	defer os.RemoveAll(dir)
	defaultPath, err := GetDefaultPath()
	assert.Nil(t, err)
	assert.EqualValues(t, dir, defaultPath)
}

func TestResolveEmptyProviderFallsBackToBuiltin(t *testing.T) {
	// No SUMMON_PROVIDER and no binary in the default dir — Resolve falls
	// back to the built-in Conjur provider. Without Conjur configuration the
	// init call returns an error, confirming the fallback path was taken.
	// Skip on machines that have a provider binary installed in the default dir
	// (e.g. summon-conjur via Homebrew), where Resolve correctly returns success.
	defaultPath, _ := GetDefaultPath()
	if entries, _ := os.ReadDir(defaultPath); len(entries) > 0 {
		t.Skip("default provider dir is non-empty on this machine; skipping fallback-to-builtin test")
	}

	t.Setenv("SUMMON_PROVIDER", "")
	t.Setenv("CONJUR_APPLIANCE_URL", "")
	t.Setenv("CONJUR_ACCOUNT", "")
	_, err := Resolve("")
	assert.Error(t, err)
}

func TestResolveFallsBackToBuiltinWhenNoProviderDir(t *testing.T) {
	t.Setenv("SUMMON_PROVIDER", "")
	t.Setenv("SUMMON_PROVIDER_PATH", "")
	// Windows looks for %ProgramW6432%\Cyberark Conjur\Summon\Providers; an
	// empty temp dir guarantees it is absent. Harmless on other platforms.
	t.Setenv("ProgramW6432", t.TempDir())
	t.Setenv("CONJUR_APPLIANCE_URL", "")
	t.Setenv("CONJUR_ACCOUNT", "")

	// Precondition: no provider directory anywhere. POSIX has a fixed
	// /usr/local/lib/summon that cannot be redirected, so skip if present.
	if _, err := GetDefaultPath(); !errors.Is(err, ErrNoProviderDir) {
		t.Skipf("a default provider directory exists on this machine (GetDefaultPath err: %v)", err)
	}

	_, err := Resolve("")
	// The error must come from the built-in Conjur provider's configuration,
	// not from the missing provider directory.
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrNoProviderDir)
	assert.NotContains(t, err.Error(), "SUMMON_PROVIDER_PATH")
}

func TestProviderResolutionOfAbsPath(t *testing.T) {
	expected := useFakeProvider(t, fakeProviderEcho)
	provider, err := Resolve(expected)

	assert.Nil(t, err)
	if err != nil {
		fmt.Printf("Error: %s\n", err.Error())
		return
	}

	assert.Equal(t, expected, provider.Path())
}

func TestProviderResolutionOfRelPath(t *testing.T) {
	f, err := os.CreateTemp("", "")
	defer os.RemoveAll(f.Name())
	f.Chmod(0755)
	f.Close() // an open handle blocks removal on Windows

	currentDir, err := os.Getwd()
	assert.Nil(t, err)
	if err != nil {
		return
	}

	relativePath, err := filepath.Rel(currentDir, f.Name())
	assert.Nil(t, err)
	if err != nil {
		return
	}

	provider, err := Resolve(relativePath)
	assert.Nil(t, err)
	if err != nil {
		return
	}

	assert.Equal(t, f.Name(), provider.Path())
}

func TestProviderResolutionViaEnvVarOfAbsPath(t *testing.T) {
	expected := useFakeProvider(t, fakeProviderEcho)
	os.Setenv("SUMMON_PROVIDER", expected)
	defer os.Unsetenv("SUMMON_PROVIDER")

	provider, err := Resolve("")

	assert.Nil(t, err)
	if err != nil {
		return
	}

	assert.Equal(t, expected, provider.Path())
}

func TestProviderResolutionViaEnvVarOfRelPath(t *testing.T) {
	f, err := os.CreateTemp("", "")
	defer os.RemoveAll(f.Name())
	f.Chmod(0755)
	f.Close() // an open handle blocks removal on Windows

	currentDir, err := os.Getwd()
	assert.Nil(t, err)
	if err != nil {
		return
	}

	relativePath, err := filepath.Rel(currentDir, f.Name())
	assert.Nil(t, err)
	if err != nil {
		return
	}

	os.Setenv("SUMMON_PROVIDER", relativePath)
	defer os.Unsetenv("SUMMON_PROVIDER")

	provider, err := Resolve("")
	assert.Nil(t, err)
	if err != nil {
		return
	}

	assert.Equal(t, f.Name(), provider.Path())
}

func TestProviderResolutionViaDefaultPathWithOneProvider(t *testing.T) {
	// Create a temp dir with a single executable binary and point the default
	// path override at it. Resolve("") should return that ExternalProvider.
	dir := t.TempDir()
	binary := filepath.Join(dir, "summon-conjur")
	f, err := os.Create(binary)
	assert.Nil(t, err)
	f.Close()
	err = os.Chmod(binary, 0755)
	assert.Nil(t, err)

	t.Setenv("SUMMON_PROVIDER", "")
	t.Setenv("SUMMON_PROVIDER_PATH", dir)

	provider, err := Resolve("")
	assert.Nil(t, err)
	if err != nil {
		return
	}
	assert.Equal(t, binary, provider.Path())
}

func TestProviderResolutionViaDefaultPathWithMultipleProviders(t *testing.T) {
	// Create a temp dir with two binaries. Resolve("") should return an error
	// because more than one provider is ambiguous.
	dir := t.TempDir()
	for _, name := range []string{"summon-conjur", "summon-aws"} {
		binary := filepath.Join(dir, name)
		f, err := os.Create(binary)
		assert.Nil(t, err)
		f.Close()
		os.Chmod(binary, 0755)
	}

	t.Setenv("SUMMON_PROVIDER", "")
	t.Setenv("SUMMON_PROVIDER_PATH", dir)

	_, err := Resolve("")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "more than one provider found")
}

// ---- Resolve (provider instance) ----

func TestResolve(t *testing.T) {
	t.Run("returns ExternalProvider instance for an external provider path", func(t *testing.T) {
		// Use the test binary as a stand-in for any executable external provider.
		exe := useFakeProvider(t, fakeProviderEcho)
		provider, err := Resolve(exe)
		assert.NoError(t, err)
		assert.NotNil(t, provider)
		assert.Equal(t, exe, provider.Path())
	})

	t.Run("returns error for builtin when Conjur is not fully configured", func(t *testing.T) {
		// Isolate from ~/.conjurrc so LoadConfig cannot succeed via file.
		isolateHome(t)
		for _, envVar := range []string{"CONJUR_APPLIANCE_URL", "CONJUR_ACCOUNT"} {
			t.Setenv(envVar, "")
		}
		_, err := Resolve("conjur")
		assert.Error(t, err)
	})

	t.Run("case-insensitive CONJUR routes to builtin", func(t *testing.T) {
		isolateHome(t)
		for _, envVar := range []string{"CONJUR_APPLIANCE_URL", "CONJUR_ACCOUNT"} {
			t.Setenv(envVar, "")
		}
		_, err := Resolve("CONJUR")
		assert.Error(t, err)
	})

	t.Run("mixed-case Conjur routes to builtin", func(t *testing.T) {
		isolateHome(t)
		for _, envVar := range []string{"CONJUR_APPLIANCE_URL", "CONJUR_ACCOUNT"} {
			t.Setenv(envVar, "")
		}
		_, err := Resolve("Conjur")
		assert.Error(t, err)
	})
}

func TestProviderCall(t *testing.T) {
	provider := useFakeProvider(t, fakeProviderEcho)
	arg := "provider.go"
	out, err := Call(context.Background(), provider, arg)

	assert.Nil(t, err)
	if err != nil {
		return
	}

	assert.Equal(t, arg, out)
}

func TestProviderCallWithExecutionError(t *testing.T) {
	provider := useFakeProvider(t, fakeProviderFail)

	out, err := Call(context.Background(), provider, "README.notafile")

	assert.Empty(t, out)
	require.Error(t, err)
	// The provider's stderr is carried in the error.
	assert.Contains(t, err.Error(), "fake provider failure")
	var callErr *CallError
	require.ErrorAs(t, err, &callErr)
	assert.Equal(t, "fake provider failure", callErr.Stderr)
}

func TestProviderCallWithBadPath(t *testing.T) {
	// A file that exists but cannot be executed: no execute bit on Unix, not a
	// valid executable image on Windows. The error wording differs per OS, so
	// only assert that Call fails and returns no output.
	bad := filepath.Join(t.TempDir(), "not-a-provider")
	require.NoError(t, os.WriteFile(bad, []byte("not an executable"), 0o600))

	out, err := Call(context.Background(), bad, "foo")

	assert.Empty(t, out)
	assert.Error(t, err)
}

func TestGetAllProviders(t *testing.T) {
	pathTo, err := os.Getwd()
	assert.Nil(t, err)
	if err != nil {
		return
	}

	choppedPathTo := filepath.Dir(pathTo) // the pkg directory

	pathToTest := filepath.Join(choppedPathTo, "command", "testversions")

	output, err := GetAllProviders(pathToTest)
	assert.Nil(t, err)
	if err != nil {
		return
	}

	expected := make([]string, 3)
	expected[0] = "testprovider"
	expected[1] = "testprovider-noversionsupport"
	expected[2] = "testprovider-trailingnewline"

	assert.EqualValues(t, output, expected)
}

func TestGetAllProviders_FiltersNonExecutables(t *testing.T) {
	dir := t.TempDir()

	writeFile := func(name string, mode os.FileMode) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), mode))
	}

	writeFile("executable-provider", 0o755)
	writeFile("also-executable", 0o111)
	writeFile("not-executable.txt", 0o644)
	writeFile("no-perms", 0o000)
	require.NoError(t, os.Mkdir(filepath.Join(dir, "a-directory"), 0o755))

	names, err := GetAllProviders(dir)
	require.NoError(t, err)
	if runtime.GOOS == "windows" {
		// Windows has no execute bit (isProviderFile accepts every file), so only
		// directories are filtered out.
		assert.ElementsMatch(t, []string{"executable-provider", "also-executable", "not-executable.txt", "no-perms"}, names)
		return
	}
	assert.ElementsMatch(t, []string{"executable-provider", "also-executable"}, names)
}

func TestGetAllProvidersWithBadPath(t *testing.T) {
	pathTo, err := os.Getwd()
	assert.Nil(t, err)
	if err != nil {
		return
	}

	choppedPathTo := filepath.Dir(pathTo) // the pkg directory

	pathToTest := filepath.Join(choppedPathTo, "command", "testversions")

	_, err = GetAllProviders(filepath.Join(pathToTest, "makebelievedir"))
	assert.NotNil(t, err)
}

func TestCallInteractiveMode(t *testing.T) {
	t.Run("provider command fails to execute", func(t *testing.T) {
		provider := "/non/existent/command"
		secrets := secretsyml.SecretsMap{
			"key1": secretsyml.SecretSpec{Path: "provider.go"},
		}

		_, errorsCh, cleanup := CallInteractiveMode(context.Background(), provider, secrets)
		defer cleanup()

		select {
		case err := <-errorsCh:
			assert.Error(t, err)
		case <-time.After(1 * time.Second):
			assert.Fail(t, "Timeout waiting for error")
		}
	})

	t.Run("provider command executes successfully", func(t *testing.T) {
		provider := useFakeProvider(t, fakeProviderInteractive)
		secrets := secretsyml.SecretsMap{
			"key1": secretsyml.SecretSpec{Path: "provider.go"},
		}

		resultsCh, errorsCh, cleanup := CallInteractiveMode(context.Background(), provider, secrets)
		defer cleanup()

		select {
		case result := <-resultsCh:
			assert.NotNil(t, result)
			assert.Nil(t, result.Error)
			assert.Equal(t, "provider.go", result.Value)

		case err := <-errorsCh:
			assert.Fail(t, "Unexpected error: %v", err)
		case <-time.After(1 * time.Second):
			assert.Fail(t, "Timeout waiting for result")
		}
	})

	t.Run("provider command executes successfully with multiple secrets", func(t *testing.T) {
		provider := useFakeProvider(t, fakeProviderInteractive)
		secrets := secretsyml.SecretsMap{
			"key1": secretsyml.SecretSpec{Path: "provider.go"},
			"key2": secretsyml.SecretSpec{Path: "provider2.go"},
			"key3": secretsyml.SecretSpec{Path: "provider3.go"},
		}
		results := make(map[string]string)

		resultsCh, errorsCh, cleanup := CallInteractiveMode(context.Background(), provider, secrets)
		defer cleanup()

		for i := 0; i < len(secrets); i++ {
			select {
			case result := <-resultsCh:
				assert.NotNil(t, result)
				assert.Nil(t, result.Error)
				results[result.Key] = result.Value
			case err := <-errorsCh:
				assert.Fail(t, "Unexpected error: %v", err)
			case <-time.After(1 * time.Second):
				assert.Fail(t, "Timeout waiting for result")
			}
		}

		assert.Equal(t, len(secrets), len(results))
		assert.Equal(t, "provider.go", results["key1"])
		assert.Equal(t, "provider2.go", results["key2"])
		assert.Equal(t, "provider3.go", results["key3"])
	})

	t.Run("provider command executes successfully with large number of secrets", func(t *testing.T) {
		provider := useFakeProvider(t, fakeProviderInteractive)

		numResults := 500
		secrets := make(secretsyml.SecretsMap, numResults)
		for i := range numResults {
			key := fmt.Sprintf("key%d", i+1)
			path := generateRandomString(100) // Generate a random string of length 100 chars
			secrets[key] = secretsyml.SecretSpec{Path: path}
		}
		results := make(map[string]string)

		resultsCh, errorsCh, cleanup := CallInteractiveMode(context.Background(), provider, secrets)
		defer cleanup()

		for range numResults {
			select {
			case result := <-resultsCh:
				assert.NotNil(t, result)
				assert.Nil(t, result.Error)
				results[result.Key] = result.Value
			case err := <-errorsCh:
				assert.Fail(t, "Unexpected error: %v", err)
			case <-time.After(1 * time.Second):
				assert.Fail(t, "Timeout waiting for result")
			}
		}

		assert.Equal(t, numResults, len(results))
		for i := range numResults {
			key := fmt.Sprintf("key%d", i+1)
			expectedValue := secrets[key].Path
			assert.Equal(t, expectedValue, results[key], "Mismatch for key %s", key)
		}
	})
}

func generateRandomString(n int) string {
	const letters = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz-_"
	ret := make([]byte, n)
	for i := range n {
		num, _ := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		ret[i] = letters[num.Int64()]
	}

	return string(ret)
}

func TestProviderTimeoutResolution(t *testing.T) {
	defaultTimeout := defaultProviderTimeout

	t.Run("call ignores CONJUR_HTTP_TIMEOUT", func(t *testing.T) {
		t.Setenv(legacyInteractiveTimeoutEnvVar, "10")
		t.Setenv(providerTimeoutEnvVar, "")
		assert.Equal(t, defaultTimeout, callTimeout())
	})

	t.Run("call uses SUMMON_PROVIDER_TIMEOUT", func(t *testing.T) {
		t.Setenv(providerTimeoutEnvVar, "2s")
		assert.Equal(t, 2*time.Second, callTimeout())
	})

	t.Run("call invalid SUMMON falls back to default", func(t *testing.T) {
		t.Setenv(providerTimeoutEnvVar, "nope")
		assert.Equal(t, defaultTimeout, callTimeout())
	})

	t.Run("stream prefers SUMMON over CONJUR", func(t *testing.T) {
		t.Setenv(providerTimeoutEnvVar, "3s")
		t.Setenv(legacyInteractiveTimeoutEnvVar, "10")
		assert.Equal(t, 3*time.Second, streamTimeout())
	})

	t.Run("stream falls back to CONJUR_HTTP_TIMEOUT seconds", func(t *testing.T) {
		t.Setenv(providerTimeoutEnvVar, "")
		t.Setenv(legacyInteractiveTimeoutEnvVar, "15")
		assert.Equal(t, 15*time.Second, streamTimeout())
	})

	t.Run("stream invalid CONJUR falls back to default", func(t *testing.T) {
		t.Setenv(providerTimeoutEnvVar, "")
		t.Setenv(legacyInteractiveTimeoutEnvVar, "abc")
		assert.Equal(t, defaultTimeout, streamTimeout())
	})

	t.Run("stream empty uses default", func(t *testing.T) {
		t.Setenv(providerTimeoutEnvVar, "")
		t.Setenv(legacyInteractiveTimeoutEnvVar, "")
		assert.Equal(t, defaultTimeout, streamTimeout())
	})
}

func TestCallTimeout(t *testing.T) {
	t.Setenv(providerTimeoutEnvVar, "200ms")
	provider := useFakeProvider(t, fakeProviderSleep)

	out, err := Call(context.Background(), provider, "ignored")
	assert.Empty(t, out)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "timed out after")
	assert.Contains(t, err.Error(), fmt.Sprintf("%q", provider)) // the error quotes the path
	assert.NotContains(t, err.Error(), "secret")
}

func TestCallCompletesWithinTimeout(t *testing.T) {
	t.Setenv(providerTimeoutEnvVar, "5s")
	provider := useFakeProvider(t, fakeProviderEcho)
	out, err := Call(context.Background(), provider, "provider.go")
	assert.NoError(t, err)
	assert.Equal(t, "provider.go", out)
}

func TestCallInteractiveModeTimeout(t *testing.T) {
	t.Setenv(providerTimeoutEnvVar, "200ms")
	provider := useFakeProvider(t, fakeProviderSleep)

	secrets := secretsyml.SecretsMap{
		"key1": secretsyml.SecretSpec{Path: "some/secret"},
	}
	_, errorsCh, cleanup := CallInteractiveMode(context.Background(), provider, secrets)
	defer cleanup()

	select {
	case err := <-errorsCh:
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "timed out after")
		assert.Contains(t, err.Error(), fmt.Sprintf("%q", provider))
		assert.NotContains(t, strings.ToLower(err.Error()), "some/secret")
	case <-time.After(3 * time.Second):
		t.Fatal("expected timeout error")
	}
}

func TestCallInteractiveModeTimeoutAfterPartialOutput(t *testing.T) {
	// Long enough for the provider to start and emit its first line before the
	// session deadline, even on a slow Windows agent.
	t.Setenv(providerTimeoutEnvVar, "1s")

	// Emits one secret value, then hangs so the session deadline expires mid-stream.
	provider := useFakeProvider(t, fakeProviderPartial)

	secrets := secretsyml.SecretsMap{
		"key1": secretsyml.SecretSpec{Path: "first/secret"},
		"key2": secretsyml.SecretSpec{Path: "second/secret"},
	}
	resultsCh, errorsCh, cleanup := CallInteractiveMode(context.Background(), provider, secrets)
	defer cleanup()

	// Drain partial results so the reader is not stuck on an unbuffered send
	// while we wait for the session deadline.
	deadline := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-resultsCh:
			if !ok {
				t.Fatal("results closed without timeout error")
			}
		case err := <-errorsCh:
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "timed out after")
			assert.Contains(t, err.Error(), fmt.Sprintf("%q", provider))
			return
		case <-deadline:
			t.Fatal("expected timeout error after partial provider output")
		}
	}
}

func TestCallInteractiveModeLegacyTimeoutEnv(t *testing.T) {
	t.Setenv(providerTimeoutEnvVar, "")
	t.Setenv(legacyInteractiveTimeoutEnvVar, "1") // 1 second
	provider := useFakeProvider(t, fakeProviderSleep)

	secrets := secretsyml.SecretsMap{
		"key1": secretsyml.SecretSpec{Path: "path"},
	}
	_, errorsCh, cleanup := CallInteractiveMode(context.Background(), provider, secrets)
	defer cleanup()

	select {
	case err := <-errorsCh:
		assert.Contains(t, err.Error(), "timed out after")
	case <-time.After(4 * time.Second):
		t.Fatal("expected legacy timeout")
	}
}

func TestCall_WallClockEnforcedWithForkingProvider(t *testing.T) {
	// Verify that SUMMON_PROVIDER_TIMEOUT bounds wall-clock time even when the
	// provider forks a grandchild that keeps the stdout pipe open.
	// Without Setpgid + WaitDelay, exec.CommandContext sends SIGKILL only to
	// the direct child; the grandchild holds the pipe and cmd.Wait blocks.
	t.Setenv(providerTimeoutEnvVar, "500ms")

	// The provider forks a long-running grandchild then exits without writing.
	// The grandchild inherits the stdout pipe reference; without WaitDelay (and,
	// on Unix, the process-group kill) the pipe would stay open and Call would
	// hang past the deadline.
	providerPath := useForkingFakeProvider(t)

	start := time.Now()
	_, err := Call(context.Background(), providerPath, "any-secret")
	elapsed := time.Since(start)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "timed out after")
	// Allow generous headroom for scheduling jitter, but enforce that we do
	// return and do not block indefinitely.
	assert.Less(t, elapsed, 5*time.Second,
		"Call should not block indefinitely when a grandchild holds the pipe")
}

func TestCallInteractiveMode_WallClockEnforcedWithForkingProvider(t *testing.T) {
	// Verify that SUMMON_PROVIDER_TIMEOUT bounds wall-clock time in interactive
	// mode even when the provider forks a grandchild that keeps the stdout pipe
	// open after the direct child exits.
	// Without cmd.Wait() being called from the context-watching goroutine,
	// WaitDelay never activates — the grandchild holds the pipe and the reader
	// goroutine blocks indefinitely, preventing cleanup from ever being reached.
	t.Setenv(providerTimeoutEnvVar, "500ms")

	// Provider forks a long-running grandchild then exits without writing to
	// stdout. The grandchild inherits the stdout write-end; without WaitDelay
	// the reader goroutine blocks for the full grandchild lifetime.
	providerPath := useForkingFakeProvider(t)

	secrets := secretsyml.SecretsMap{
		"ANY": {Tags: []secretsyml.YamlTag{secretsyml.Var}, Path: "some/secret"},
	}

	start := time.Now()
	resultsCh, errorsCh, cleanup := CallInteractiveMode(context.Background(), providerPath, secrets)
	defer cleanup()

	select {
	case <-resultsCh:
	case <-errorsCh:
	}
	elapsed := time.Since(start)

	assert.Less(t, elapsed, 5*time.Second,
		"CallInteractiveMode should not block indefinitely when a grandchild holds the pipe")
}

func TestIsBuiltinTarget(t *testing.T) {
	tests := []struct {
		name        string
		providerArg string
		envProvider string
		expected    bool
	}{
		// Explicit "conjur" arg (case-insensitive) always routes to built-in.
		{
			name:        "providerArg=conjur always routes to built-in",
			providerArg: "conjur",
			expected:    true,
		},
		{
			name:        "providerArg=CONJUR routes to built-in (case-insensitive)",
			providerArg: "CONJUR",
			expected:    true,
		},
		{
			name:        "providerArg=Conjur routes to built-in (mixed case)",
			providerArg: "Conjur",
			expected:    true,
		},

		// Empty providerArg: only routes to built-in when SUMMON_PROVIDER
		// explicitly names the built-in. Unset/empty env defers to the
		// default-directory lookup in Resolve.
		{
			name:        "providerArg empty and SUMMON_PROVIDER unset defers to dir lookup",
			providerArg: "",
			envProvider: "",
			expected:    false,
		},
		{
			name:        "providerArg empty and SUMMON_PROVIDER=conjur routes to built-in",
			providerArg: "",
			envProvider: "conjur",
			expected:    true,
		},
		{
			name:        "providerArg empty and SUMMON_PROVIDER=CONJUR routes to built-in (case-insensitive)",
			providerArg: "",
			envProvider: "CONJUR",
			expected:    true,
		},

		// FR-004: external-provider cases
		{
			name:        "providerArg=/path/to/binary routes to external",
			providerArg: "/path/to/binary",
			expected:    false,
		},
		{
			name:        "providerArg=summon-conjur routes to external",
			providerArg: "summon-conjur",
			expected:    false,
		},
		{
			name:        "providerArg empty and SUMMON_PROVIDER=summon-conjur routes to external",
			providerArg: "",
			envProvider: "summon-conjur",
			expected:    false,
		},
		{
			name:        "providerArg empty and SUMMON_PROVIDER=/abs/path routes to external",
			providerArg: "",
			envProvider: "/usr/local/bin/summon-conjur",
			expected:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SUMMON_PROVIDER", tc.envProvider)

			got := IsBuiltinTarget(tc.providerArg)

			assert.Equal(t, tc.expected, got)
		})
	}
}

// isolateHome points the home directory at an empty temp dir so no user config
// (e.g. ~/.conjurrc) leaks into the test: HOME on Unix, USERPROFILE on Windows.
func isolateHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func TestWindowsProgramFilesDir(t *testing.T) {
	assert.Equal(t, `D:\Programs`, windowsProgramFilesDir(`D:\Programs`))
	// The fallback must be drive-absolute: filepath.Join("C:", "Program Files")
	// yields the drive-relative `C:Program Files`.
	assert.Equal(t, `C:\Program Files`, windowsProgramFilesDir(""))
}

func TestCallInteractiveModeNoGoroutineLeak(t *testing.T) {
	provider := useFakeProvider(t, fakeProviderNoisyFail)

	secrets := secretsyml.SecretsMap{"key1": secretsyml.SecretSpec{Path: "some/secret"}}
	baseline := runtime.NumGoroutine()

	for i := 0; i < 10; i++ {
		_, errorsCh, cleanup := CallInteractiveMode(context.Background(), provider, secrets)
		select {
		case err := <-errorsCh: // like the fetcher: take one error, then clean up
			require.Error(t, err)
		case <-time.After(3 * time.Second):
			t.Fatal("expected an error")
		}
		cleanup()
	}

	// Plain poll loop: require.Eventually spawns goroutines of its own.
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > baseline && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	assert.LessOrEqual(t, runtime.NumGoroutine(), baseline, "goroutines leaked")
}

// TestCall_MissingBinaryRejectsViaLookPath verifies that Call returns an error
// that wraps "provider binary not found" when the binary does not exist.
// This documents the exec.LookPath gate added for Snyk CWE-78.
func TestCall_MissingBinaryRejectsViaLookPath(t *testing.T) {
	_, err := Call(context.Background(), "/non/existent/provider", "somevar")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "provider binary not found")
}

// TestCallInteractiveMode_MissingBinaryRejectsViaLookPath verifies that
// CallInteractiveMode returns an error that wraps "provider binary not found"
// when the binary does not exist.
func TestCallInteractiveMode_MissingBinaryRejectsViaLookPath(t *testing.T) {
	secrets := secretsyml.SecretsMap{
		"KEY": {Path: "some/var"},
	}
	_, errorsCh, cleanup := CallInteractiveMode(context.Background(), "/non/existent/provider", secrets)
	defer cleanup()
	select {
	case err := <-errorsCh:
		require.Error(t, err)
		assert.Contains(t, err.Error(), "provider binary not found")
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for error")
	}
}
