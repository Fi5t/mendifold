//go:build unix

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestCLIClosedStdoutPipeAfterPublication(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "mendifold")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	input := testFile(t, "tetra.stl", asciiFixture(baseTetra()))
	for _, mode := range []string{"text", "json"} {
		t.Run(mode, func(t *testing.T) {
			command := func(out string) *exec.Cmd {
				args := []string{"repair", "--output", out}
				if mode == "json" {
					args = append(args, "--json")
				}
				return exec.Command(binary, append(args, input)...)
			}

			baseline := filepath.Join(t.TempDir(), "baseline.stl")
			openPipeReport, err := command(baseline).Output()
			if err != nil || !bytes.Contains(openPipeReport, []byte(baseline)) {
				t.Fatalf("repair with open stdout pipe: %v, report %q", err, openPipeReport)
			}
			want := fileBytes(t, baseline)

			fileDestination := filepath.Join(t.TempDir(), "file-stdout.stl")
			reportFile, err := os.Create(filepath.Join(t.TempDir(), "stdout.log"))
			if err != nil {
				t.Fatal(err)
			}
			cmd := command(fileDestination)
			cmd.Stdout = reportFile
			runErr := cmd.Run()
			if err := errors.Join(runErr, reportFile.Close()); err != nil {
				t.Fatal(err)
			}
			fileReport := fileBytes(t, reportFile.Name())
			if !bytes.Equal(fileReport, bytes.ReplaceAll(openPipeReport, []byte(baseline), []byte(fileDestination))) ||
				!bytes.Equal(fileBytes(t, fileDestination), want) {
				t.Fatal("repair with file stdout differs from the open pipe control")
			}

			dir := t.TempDir()
			out := filepath.Join(dir, "published.stl")
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := reader.Close(); err != nil {
				t.Fatal(errors.Join(err, writer.Close()))
			}
			var stderr bytes.Buffer
			cmd = command(out)
			cmd.Stdout, cmd.Stderr = writer, &stderr
			runErr = cmd.Run()
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			var exit *exec.ExitError
			if !errors.As(runErr, &exit) || exit.ExitCode() != 4 {
				t.Errorf("closed stdout pipe: want exit 4, got %v with stderr %q", runErr, stderr.String())
			}
			diagnostic := stderr.String()
			if !strings.Contains(diagnostic, "already published to "+strconv.Quote(out)) ||
				!strings.Contains(diagnostic, syscall.EPIPE.Error()) {
				t.Errorf("want published path %q and EPIPE on stderr, got %q", out, diagnostic)
			}
			if !bytes.Equal(fileBytes(t, out), want) {
				t.Fatal("verified destination differs from the normal repair")
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(out) {
				t.Fatalf("want just the verified destination, got %v (%v)", entries, err)
			}
		})
	}
}
