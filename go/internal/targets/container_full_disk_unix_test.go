//go:build unix

package targets

import (
	"os"
	"strings"
	"testing"

	"github.com/BrokkAi/mjolnir/go/internal/core"
)

// The engine and the command it runs in a container share an error stream. A
// path in it is the host's only when the engine failed.
func TestAContainerCommandsFullDiskIsPlacedByWhatFailed(t *testing.T) {
	for name, test := range map[string]struct{ path, status, full string }{
		"engine":                   {"$HOME/" + core.ContainerStoragePodman.Path() + "/exec", "125", EngineStorageMount},
		"command in the container": {core.TemporaryDirectory + "/file", "1", WholeHost},
	} {
		t.Run(name, func(t *testing.T) {
			host := NewFullDiskHost(t)
			bin := t.TempDir()
			core.InstallScriptOnlyFake(bin, "podman", `message='Auf dem Gerät ist kein Speicherplatz mehr verfügbar'
[ "$LC_ALL" != C ] || message='No space left on device'
echo "Error: open `+test.path+`: $message" >&2
exit `+test.status+`
`)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			_, err := ExecuteChecked(core.ProcessExecutor{}, core.LocatorCommand(core.SshTrafficClassControl, host.Container(), []string{"true"}))
			host.CheckRecorded(t, err, test.full)
		})
	}
}

// The host's part of a container command needs no room on the host's disk.
func TestAContainerCommandRunsOnAHostWithAFullDisk(t *testing.T) {
	host := NewFullDiskHost(t)
	command := core.LocatorCommand(core.SshTrafficClassControl, host.Container(), []string{"sh", "-c", "printf %s \"$1\"; exit 3", "sh", "ran"})
	output, err := core.ProcessExecutor{}.Execute(&command)
	if err != nil {
		t.Fatal(err)
	}
	if text := strings.TrimPrefix(string(output.Stdout), core.SSHStartMarker); text != "ran" || output.Status != 3 {
		t.Fatalf("status %d, stdout %q, stderr %q", output.Status, output.Stdout, output.Stderr)
	}
}

// The container home and the Nitro /tmp steps only run in the container, so a
// path in their errors is the container's and holds the whole host.
func TestContainerHomeAndNitroTmpFullDiskAreInTheContainer(t *testing.T) {
	const failure = `message='Auf dem Gerät ist kein Speicherplatz mehr verfügbar'
[ "$LC_ALL" != C ] || message='No space left on device'
echo "Error: open /var/lib/hel/file: $message" >&2
exit 1
`
	t.Run("container home", func(t *testing.T) {
		host := NewFullDiskHost(t)
		bin := t.TempDir()
		// Only the mkdir of the home fails; the queries run as the host's fake does.
		core.InstallScriptOnlyFake(bin, "podman", "case \"$*\" in *mkdir*)\n"+failure+";; esac\n"+fullDiskHostPodman)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		err := InitializeContainerHome(host.Container(), core.ProcessExecutor{})
		host.CheckRecorded(t, err, WholeHost)
	})
	t.Run("nitro tmp", func(t *testing.T) {
		host := NewFullDiskHost(t)
		bin := t.TempDir()
		// The engine is reached through `sudo -n <worker> microvm`; run it directly.
		core.InstallScriptOnlyFake(bin, "sudo", `shift 2; exec "$@"`)
		core.InstallScriptOnlyFake(bin, "microvm", failure)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		template := &core.TargetsContainerTemplate{Image: "hel:test", PullPolicy: core.ImagePullPolicyMissing}
		commands, err := nitroContainerRun(template, "mj-test", FullDiskSession, "test", nil, host.SSH, "/home/hel/work", nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ExecuteChecked(core.ProcessExecutor{}, commands[1])
		host.CheckRecorded(t, err, WholeHost)
	})
}
