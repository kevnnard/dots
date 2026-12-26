package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sessionHome(t *testing.T) string {
	t.Helper()
	repo := engramBackupRepo(t)
	useEngram(t, false)
	home := os.Getenv("HOME")
	project := "--" + strings.ReplaceAll(strings.TrimPrefix(home, "/"), "/", "-") + "-app--"
	writeTestFile(t, filepath.Join(home, ".gentle-shell/agent/sessions", project, "s.jsonl"), []byte(`{"cwd":"`+home+`/app"}`+"\n"))
	return repo
}

func TestSessionsTravelOnlyWhenAsked(t *testing.T) {
	repo := sessionHome(t)
	for _, asked := range []bool{false, true} {
		stage := filepath.Join(t.TempDir(), "stage")
		args := []string{"--dir", repo, "--out", stage}
		if asked {
			args = append(args, "--sessions")
		}
		if out, err := runBackup(t, args...); err != nil {
			t.Fatalf("backup: %v\n%s", err, out)
		}
		_, err := os.Stat(filepath.Join(stage, "configs/gentle-shell-sessions/__HOME__-app--/s.jsonl"))
		if (err == nil) != asked {
			t.Errorf("asked %v: %v", asked, err)
		}
	}
}

func TestSessionsNeedAFullBackup(t *testing.T) {
	repo := sessionHome(t)
	if out, err := runBackup(t, "zsh", "--sessions", "--dir", repo); err == nil {
		t.Errorf("must fail:\n%s", out)
	}
}

func TestFullBackupDropsFilesThatNoLongerExist(t *testing.T) {
	repo := sessionHome(t)
	stage := filepath.Join(os.Getenv("HOME"), ".cache/dots/backup")
	old := filepath.Join(stage, "configs/gone/old.conf")
	writeTestFile(t, old, []byte("old\n"))
	if out, err := runBackup(t, "zsh", "--dir", repo); err != nil {
		t.Fatalf("backup: %v\n%s", err, out)
	}
	if _, err := os.Stat(old); err != nil {
		t.Errorf("a single app backup must keep the rest: %v", err)
	}
	if out, err := runBackup(t, "--dir", repo); err != nil {
		t.Fatalf("backup: %v\n%s", err, out)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("stale file still staged: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stage, "manifest.yaml")); err != nil {
		t.Error(err)
	}
}
