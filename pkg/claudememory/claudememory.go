package claudememory

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kevnnard/dots/pkg/homepath"
)

const (
	StagedDir = "configs/claude-memory"
	indexFile = "MEMORY.md"
)

var (
	notAlphanumeric = regexp.MustCompile(`[^A-Za-z0-9]`)
	indexTarget     = regexp.MustCompile(`^\s*[-*] \[.*?\]\(([^)]+)\)`)
)

func slug(path string) string {
	return notAlphanumeric.ReplaceAllString(filepath.Clean(path), "-")
}

func projectsDir(home string) string {
	return filepath.Join(home, ".claude", "projects")
}

func Export(home, stage string) (string, error) {
	projects, err := os.ReadDir(projectsDir(home))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	homeSlug, count := slug(home), 0
	for _, project := range projects {
		name := project.Name()
		if rest, ok := strings.CutPrefix(name, homeSlug); ok && (rest == "" || rest[0] == '-') {
			name = homepath.Token + rest
		}
		source := filepath.Join(projectsDir(home), project.Name(), "memory")
		err := eachFile(source, func(rel string, data []byte) error {
			count++
			dest := filepath.Join(stage, StagedDir, name, rel)
			if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
				return err
			}
			return os.WriteFile(dest, homepath.Tokenize(data, home), 0o600)
		})
		if err != nil {
			return "", err
		}
	}
	if count == 0 {
		return "ℹ️  There are no Claude Code memories to export", nil
	}
	return fmt.Sprintf("🧠 Claude Code memories exported: %d", count), nil
}

func Import(dir, home string, dryRun bool) (string, error) {
	staged := filepath.Join(dir, StagedDir)
	projects, err := os.ReadDir(staged)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	added, present, entries := 0, 0, 0
	for _, project := range projects {
		name := project.Name()
		if rest, ok := strings.CutPrefix(name, homepath.Token); ok {
			name = slug(home) + rest
		}
		target := filepath.Join(projectsDir(home), name, "memory")
		err := eachFile(filepath.Join(staged, project.Name()), func(rel string, data []byte) error {
			data = homepath.Expand(data, home)
			dest := filepath.Join(target, rel)
			current, err := os.ReadFile(dest)
			switch {
			case errors.Is(err, fs.ErrNotExist):
				added++
				if dryRun {
					return nil
				}
				return create(dest, data)
			case err != nil:
				return err
			}
			present++
			if rel != indexFile {
				return nil
			}
			missing := missingEntries(string(current), string(data))
			entries += len(missing)
			if dryRun || len(missing) == 0 {
				return nil
			}
			return appendEntries(dest, current, missing)
		})
		if err != nil {
			return "", err
		}
	}
	switch {
	case added+present == 0:
		return "ℹ️  The backup has no Claude Code memories", nil
	case dryRun:
		return fmt.Sprintf("🧠 Claude Code memories: would add %d, %d already present and kept, %d index entries to append", added, present, entries), nil
	}
	return fmt.Sprintf("🧠 Claude Code memories: %d added, %d already present and kept, %d index entries appended", added, present, entries), nil
}

func eachFile(root string, visit func(rel string, data []byte) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path == root {
			return nil
		}
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return visit(rel, data)
	})
}

func create(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func missingEntries(current, incoming string) []string {
	have := map[string]bool{}
	for _, line := range strings.Split(current, "\n") {
		if m := indexTarget.FindStringSubmatch(line); m != nil {
			have[m[1]] = true
		}
	}
	var missing []string
	for _, line := range strings.Split(incoming, "\n") {
		if m := indexTarget.FindStringSubmatch(line); m != nil && !have[m[1]] {
			have[m[1]] = true
			missing = append(missing, strings.TrimRight(line, "\r"))
		}
	}
	return missing
}

func appendEntries(path string, current []byte, lines []string) error {
	text := strings.Join(lines, "\n") + "\n"
	if len(current) > 0 && current[len(current)-1] != '\n' {
		text = "\n" + text
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Close())
}
