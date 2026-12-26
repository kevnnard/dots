package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFullBackupStagesClaudeMemories(t *testing.T) {
	repo := engramBackupRepo(t)
	useEngram(t, false)
	home := os.Getenv("HOME")
	project := strings.NewReplacer("/", "-", ".", "-", "_", "-").Replace(home) + "-app"
	writeTestFile(t, filepath.Join(home, ".claude", "projects", project, "memory", "a.md"), []byte("a\n"))
	stage := filepath.Join(t.TempDir(), "stage")
	if out, err := runBackup(t, "--dir", repo, "--out", stage); err != nil {
		t.Fatalf("backup: %v\n%s", err, out)
	}
	if data, err := os.ReadFile(filepath.Join(stage, "configs/claude-memory/__HOME__-app/a.md")); err != nil || string(data) != "a\n" {
		t.Errorf("staged memory = %q, %v", data, err)
	}
}

func TestReplaceExistingKeepsClaudeMemories(t *testing.T) {
	fx := newCLIFixture(t)
	useEngram(t, false)
	home := os.Getenv("HOME")
	memory := filepath.Join(home, ".claude", "projects", "-other-app", "memory")
	writeTestFile(t, filepath.Join(memory, "a.md"), []byte("mine\n"))
	writeTestFile(t, filepath.Join(fx.repo, "configs/claude-memory/-other-app/a.md"), []byte("theirs\n"))
	writeTestFile(t, filepath.Join(fx.repo, "configs/claude-memory/-other-app/b.md"), []byte("new\n"))

	out, err := runRestore(t, "--with-config", "--replace-existing", "--dry-run", "--dir", fx.repo)
	if err != nil || !strings.Contains(out, "would add 1") {
		t.Fatalf("dry run: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(memory, "b.md")); !os.IsNotExist(err) {
		t.Fatal("dry run wrote a memory")
	}
	if out, err := runRestore(t, "-i", "--with-config", "--replace-existing", "--dir", fx.repo); err != nil {
		t.Fatalf("restore: %v\n%s", err, out)
	}
	for name, want := range map[string]string{"a.md": "mine\n", "b.md": "new\n"} {
		if got, _ := os.ReadFile(filepath.Join(memory, name)); string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
