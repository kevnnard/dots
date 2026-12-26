package shellsessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const body = `{"type":"message","text":"in /home/pc/app"}` + "\n"

func session(home, project string) string {
	return filepath.Join(home, ".gentle-shell", "agent", "sessions", folder(filepath.Join(home, project)), "s.jsonl")
}

func header(cwd string) string {
	return `{"type":"session","version":3,"id":"s","cwd":"` + cwd + `"}` + "\n"
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func setup(t *testing.T) (pc, mac, stage string) {
	root := t.TempDir()
	pc, mac, stage = filepath.Join(root, "pc"), filepath.Join(root, "mac"), filepath.Join(root, "stage")
	write(t, session(pc, "app"), header(filepath.Join(pc, "app"))+body)
	return pc, mac, stage
}

func move(t *testing.T, pc, mac, stage string) string {
	t.Helper()
	if _, err := Export(pc, stage); err != nil {
		t.Fatal(err)
	}
	line, err := Import(stage, mac, false)
	if err != nil {
		t.Fatal(err)
	}
	return line
}

func TestMissingSessionOpensInTheProjectOfTheOtherHome(t *testing.T) {
	pc, mac, stage := setup(t)
	line := move(t, pc, mac, stage)
	if got, want := read(t, session(mac, "app")), header(filepath.Join(mac, "app"))+body; got != want {
		t.Errorf("session = %q\nwant %q", got, want)
	}
	if !strings.Contains(line, "1 added") {
		t.Errorf("line = %q", line)
	}
}

func TestContinuedSessionGainsOnlyItsNewMessages(t *testing.T) {
	pc, mac, stage := setup(t)
	move(t, pc, mac, stage)
	write(t, session(pc, "app"), header(filepath.Join(pc, "app"))+body+body+`{"unfinished`)
	line := move(t, pc, mac, stage)
	if got, want := read(t, session(mac, "app")), header(filepath.Join(mac, "app"))+body+body; got != want {
		t.Errorf("session = %q\nwant %q", got, want)
	}
	if !strings.Contains(line, "1 continued") {
		t.Errorf("line = %q", line)
	}
}

func TestSessionContinuedHereIsNeverReplaced(t *testing.T) {
	pc, mac, stage := setup(t)
	mine := header(filepath.Join(mac, "app")) + body + `{"type":"message","text":"mine"}` + "\n"
	write(t, session(mac, "app"), mine)
	write(t, session(pc, "app"), header(filepath.Join(pc, "app"))+body+body+body)
	line := move(t, pc, mac, stage)
	if got := read(t, session(mac, "app")); got != mine {
		t.Errorf("replaced: %q", got)
	}
	if !strings.Contains(line, "0 added, 0 continued, 1 kept") {
		t.Errorf("line = %q", line)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	pc, mac, stage := setup(t)
	if _, err := Export(pc, stage); err != nil {
		t.Fatal(err)
	}
	if line, err := Import(stage, mac, true); err != nil || !strings.Contains(line, "would add 1") {
		t.Errorf("line = %q, err = %v", line, err)
	}
	if _, err := os.Stat(mac); !os.IsNotExist(err) {
		t.Error("dry run wrote files")
	}
}

func TestBackupWithoutSessionsSaysNothing(t *testing.T) {
	_, mac, stage := setup(t)
	if line, err := Import(stage, mac, false); err != nil || line != "" {
		t.Errorf("line = %q, err = %v", line, err)
	}
}
