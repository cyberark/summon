package provider

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The provider tests need an executable that behaves like a summon provider.
// Shell scripts and tools such as ls or base64 are not available on Windows, so
// the test binary plays that role instead: when fakeProviderEnv is set, TestMain
// runs the selected fake provider and exits before any test runs. Call and
// CallInteractiveMode pass the provider only a path argument (or nothing), so
// the mode has to travel in the environment, which child processes inherit.
const fakeProviderEnv = "SUMMON_TEST_FAKE_PROVIDER_MODE"

// fakeProviderPIDFileEnv names a file in which fakeProviderFork records its
// grandchild's process ID.
const fakeProviderPIDFileEnv = "SUMMON_TEST_FAKE_PROVIDER_PID_FILE"

const (
	// fakeProviderEcho prints its first argument, like a one-shot provider.
	fakeProviderEcho = "echo"
	// fakeProviderFail writes to stderr and exits 1.
	fakeProviderFail = "fail"
	// fakeProviderInteractive reads one secret path per line from stdin and
	// writes each back base64 encoded, like a provider in interactive mode.
	fakeProviderInteractive = "interactive"
	// fakeProviderSleep blocks until it is killed (or fakeProviderMaxSleep passes).
	fakeProviderSleep = "sleep"
	// fakeProviderPartial reads one secret path, answers it, then blocks like
	// fakeProviderSleep: output that stops partway through a session.
	fakeProviderPartial = "partial"
	// fakeProviderNoisyFail writes several lines to stderr and exits 1.
	fakeProviderNoisyFail = "noisyfail"
	// fakeProviderFork starts a long-lived grandchild that inherits stdout, then
	// exits at once without writing: the grandchild keeps the output pipe open
	// after the provider itself is gone.
	fakeProviderFork = "fork"
)

// fakeProviderMaxSleep bounds the blocking modes so a leaked process cannot
// outlive the test run (and keep the test binary locked on Windows).
const fakeProviderMaxSleep = 10 * time.Second

func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeProviderEnv); mode != "" {
		os.Exit(runFakeProvider(mode, os.Args[1:]))
	}
	os.Exit(m.Run())
}

func runFakeProvider(mode string, args []string) int {
	switch mode {
	case fakeProviderEcho:
		if len(args) > 0 {
			fmt.Println(args[0])
		}
		return 0
	case fakeProviderFail:
		fmt.Fprintln(os.Stderr, "fake provider failure")
		return 1
	case fakeProviderSleep:
		time.Sleep(fakeProviderMaxSleep)
		return 0
	case fakeProviderPartial:
		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() {
			fmt.Println(base64.StdEncoding.EncodeToString([]byte(scanner.Text())))
		}
		time.Sleep(fakeProviderMaxSleep)
		return 0
	case fakeProviderFork:
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		grandchild := exec.Command(exe)
		// Later duplicates win, so the grandchild blocks instead of forking again.
		grandchild.Env = append(os.Environ(), fakeProviderEnv+"="+fakeProviderSleep)
		grandchild.Stdout = os.Stdout
		grandchild.Stderr = os.Stderr
		if err := grandchild.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		// Tell the test which process to clean up: on Windows a still-running
		// grandchild locks the test binary and go test then fails to delete it.
		if pidFile := os.Getenv(fakeProviderPIDFileEnv); pidFile != "" {
			if err := os.WriteFile(pidFile, []byte(strconv.Itoa(grandchild.Process.Pid)), 0o600); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 2
			}
		}
		return 0
	case fakeProviderNoisyFail:
		for i := 1; i <= 5; i++ {
			fmt.Fprintf(os.Stderr, "err %d\n", i)
		}
		return 1
	case fakeProviderInteractive:
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			fmt.Println(base64.StdEncoding.EncodeToString([]byte(scanner.Text())))
		}
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown fake provider mode %q\n", mode)
		return 2
	}
}

// useFakeProvider returns the path of an executable that behaves as the given
// fake provider mode, for passing to Resolve, Call or CallInteractiveMode. The
// mode is set for the rest of the test. The path is the running test binary:
// never remove it.
func useFakeProvider(t *testing.T, mode string) string {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	t.Setenv(fakeProviderEnv, mode)
	return exe
}

// useForkingFakeProvider is useFakeProvider for fakeProviderFork. It also kills
// the grandchild the provider leaves behind when the test ends. A grandchild
// outliving the test run keeps the test binary open, which on Windows makes
// go test fail with "Access is denied" while deleting it.
func useForkingFakeProvider(t *testing.T) string {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	t.Setenv(fakeProviderPIDFileEnv, pidFile)
	provider := useFakeProvider(t, fakeProviderFork)
	t.Cleanup(func() {
		data, err := os.ReadFile(pidFile)
		if err != nil {
			return // the provider was stopped before it started a grandchild
		}
		pid, err := strconv.Atoi(string(data))
		if err != nil {
			t.Errorf("invalid grandchild pid file contents %q: %v", data, err)
			return
		}
		if proc, err := os.FindProcess(pid); err == nil {
			_ = proc.Kill() // already exited is fine
		}
	})
	return provider
}
