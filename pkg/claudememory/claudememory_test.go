package claudememory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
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

func homes(t *testing.T) (pc, mac, stage string) {
	root := t.TempDir()
	return filepath.Join(root, "pc.home"), filepath.Join(root, "mac"), filepath.Join(root, "stage")
}

func memory(home, project, file string) string {
	return filepath.Join(home, ".claude", "projects", slug(filepath.Join(home, project)), "memory", file)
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

func TestMissingMemoriesReachTheProjectOfTheOtherHome(t *testing.T) {
	pc, mac, stage := homes(t)
	write(t, memory(pc, "Projects/app", "tests.md"), "run "+pc+"/bin/test\n")
	write(t, memory(pc, "", "global.md"), "g\n")
	write(t, filepath.Join(filepath.Dir(filepath.Dir(memory(pc, "Projects/app", "x"))), "chat.jsonl"), "chat\n")

	line := move(t, pc, mac, stage)

	if got := read(t, memory(mac, "Projects/app", "tests.md")); got != "run "+mac+"/bin/test\n" {
		t.Errorf("memory = %q", got)
	}
	if got := read(t, memory(mac, "", "global.md")); got != "g\n" {
		t.Errorf("home memory = %q", got)
	}
	if !strings.Contains(line, "2 added") {
		t.Errorf("line = %q", line)
	}
	chats, _ := filepath.Glob(filepath.Join(stage, "configs", "claude-memory", "*", "chat.jsonl"))
	if len(chats) != 0 {
		t.Errorf("chats must not travel: %v", chats)
	}
}

func TestExistingMemoriesAreNeverReplaced(t *testing.T) {
	pc, mac, stage := homes(t)
	write(t, memory(pc, "app", "a.md"), "from pc\n")
	write(t, memory(mac, "app", "a.md"), "from mac\n")
	write(t, memory(mac, "app", "only-mac.md"), "keep\n")

	line := move(t, pc, mac, stage)

	if got := read(t, memory(mac, "app", "a.md")); got != "from mac\n" {
		t.Errorf("replaced: %q", got)
	}
	if got := read(t, memory(mac, "app", "only-mac.md")); got != "keep\n" {
		t.Errorf("only-mac = %q", got)
	}
	if !strings.Contains(line, "0 added, 1 already present") {
		t.Errorf("line = %q", line)
	}
}

func TestIndexGainsOnlyTheMissingEntries(t *testing.T) {
	pc, mac, stage := homes(t)
	write(t, memory(pc, "app", "MEMORY.md"), "- [A](a.md) — pc text\n- [B](b.md) — new\n")
	write(t, memory(mac, "app", "MEMORY.md"), "- [A](a.md) — mac text\n- [C](c.md) — mac")
	want := "- [A](a.md) — mac text\n- [C](c.md) — mac\n- [B](b.md) — new\n"

	move(t, pc, mac, stage)
	move(t, pc, mac, stage)

	if got := read(t, memory(mac, "app", "MEMORY.md")); got != want {
		t.Errorf("index = %q\nwant %q", got, want)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	pc, mac, stage := homes(t)
	write(t, memory(pc, "app", "a.md"), "a\n")
	if _, err := Export(pc, stage); err != nil {
		t.Fatal(err)
	}
	line, err := Import(stage, mac, true)
	if err != nil || !strings.Contains(line, "would add 1") {
		t.Errorf("line = %q, err = %v", line, err)
	}
	if _, err := os.Stat(mac); !os.IsNotExist(err) {
		t.Error("dry run wrote files")
	}
}

func TestLinksAreNotFollowed(t *testing.T) {
	pc, mac, stage := homes(t)
	secret := filepath.Join(t.TempDir(), "secret")
	write(t, secret, "private\n")
	write(t, memory(pc, "app", "a.md"), "a\n")
	if err := os.Symlink(secret, memory(pc, "app", "link.md")); err != nil {
		t.Fatal(err)
	}
	move(t, pc, mac, stage)
	if _, err := os.Lstat(memory(mac, "app", "link.md")); !os.IsNotExist(err) {
		t.Error("a link must not travel")
	}
}

func TestNoMemoriesIsNotAnError(t *testing.T) {
	pc, mac, stage := homes(t)
	if line, err := Export(pc, stage); err != nil || !strings.Contains(line, "no Claude Code memories") {
		t.Errorf("export = %q, %v", line, err)
	}
	if line, err := Import(stage, mac, false); err != nil || !strings.Contains(line, "no Claude Code memories") {
		t.Errorf("import = %q, %v", line, err)
	}
}
