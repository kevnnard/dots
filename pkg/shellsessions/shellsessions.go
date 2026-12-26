package shellsessions

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kevnnard/dots/pkg/homepath"
)

const StagedDir = "configs/gentle-shell-sessions"

var separators = regexp.MustCompile(`[/\\:]`)

func homePrefix(home string) string {
	return "--" + separators.ReplaceAllString(strings.TrimLeft(filepath.Clean(home), `/\`), "-")
}

func folder(cwd string) string { return homePrefix(cwd) + "--" }

func sessionsDir(home string) string {
	return filepath.Join(home, ".gentle-shell", "agent", "sessions")
}

func Export(home, stage string) (string, error) {
	count := 0
	err := eachSession(sessionsDir(home), func(project, name string, data []byte) error {
		end := bytes.LastIndexByte(data, '\n') + 1
		if end == 0 {
			return nil
		}
		if rest, ok := strings.CutPrefix(project, homePrefix(home)); ok && strings.HasPrefix(rest, "-") {
			project = homepath.Token + rest
		}
		count++
		return create(filepath.Join(stage, StagedDir, project, name), onHeader(data[:end], home, homepath.Tokenize), os.O_TRUNC)
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("💬 Gentle Shell sessions exported: %d", count), nil
}

func Import(dir, home string, dryRun bool) (string, error) {
	added, continued, kept := 0, 0, 0
	err := eachSession(filepath.Join(dir, StagedDir), func(project, name string, data []byte) error {
		if rest, ok := strings.CutPrefix(project, homepath.Token); ok {
			project = homePrefix(home) + rest
		}
		data = onHeader(data, home, homepath.Expand)
		dest := filepath.Join(sessionsDir(home), project, name)
		current, err := os.ReadFile(dest)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			added++
			if dryRun {
				return nil
			}
			return create(dest, data, os.O_EXCL)
		case err != nil:
			return err
		case len(data) == len(current) || !bytes.HasPrefix(data, current):
			kept++
			return nil
		}
		continued++
		if dryRun {
			return nil
		}
		return appendTo(dest, data[len(current):])
	})
	switch {
	case err != nil:
		return "", err
	case added+continued+kept == 0:
		return "", nil
	case dryRun:
		return fmt.Sprintf("💬 Gentle Shell sessions: would add %d, continue %d and keep %d", added, continued, kept), nil
	}
	return fmt.Sprintf("💬 Gentle Shell sessions: %d added, %d continued, %d kept", added, continued, kept), nil
}

func eachSession(root string, visit func(project, name string, data []byte) error) error {
	projects, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, project := range projects {
		if !project.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(root, project.Name()))
		if err != nil {
			return err
		}
		for _, file := range files {
			if !file.Type().IsRegular() || filepath.Ext(file.Name()) != ".jsonl" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(root, project.Name(), file.Name()))
			if err != nil {
				return err
			}
			if err := visit(project.Name(), file.Name(), data); err != nil {
				return err
			}
		}
	}
	return nil
}

func onHeader(data []byte, home string, rewrite func([]byte, string) []byte) []byte {
	end := bytes.IndexByte(data, '\n') + 1
	return append(bytes.Clone(rewrite(data[:end], home)), data[end:]...)
}

func create(path string, data []byte, flag int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeTo(path, data, os.O_CREATE|flag)
}

func appendTo(path string, data []byte) error {
	return writeTo(path, data, os.O_APPEND)
}

func writeTo(path string, data []byte, flag int) error {
	f, err := os.OpenFile(path, os.O_WRONLY|flag, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}
