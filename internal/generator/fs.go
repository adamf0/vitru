package generator

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"text/template"
)

type Report struct {
	Created []string
	Updated []string
	Skipped []string
}

func (r *Report) Merge(other *Report) {
	if r == nil || other == nil {
		return
	}
	r.Created = append(r.Created, other.Created...)
	r.Updated = append(r.Updated, other.Updated...)
	r.Skipped = append(r.Skipped, other.Skipped...)
}

type Writer struct {
	Root   string
	Force  bool
	Report Report
}

func NewWriter(root string, force bool) (*Writer, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	return &Writer{Root: abs, Force: force}, nil
}

func (w *Writer) resolveSafe(rel string) (string, error) {
	clean := filepath.Clean(rel)
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("invalid output path %q", rel)
	}
	full := filepath.Join(w.Root, clean)
	relCheck, err := filepath.Rel(w.Root, full)
	if err != nil || strings.HasPrefix(relCheck, "..") {
		return "", fmt.Errorf("path escapes project root: %q", rel)
	}
	return full, nil
}

// WriteFile writes a file. If skipIfExists is true and the file exists (without --force),
// it skips cleanly; otherwise existing files cause an error unless --force is set.
func (w *Writer) WriteFile(rel, content string, skipIfExists bool) error {
	full, err := w.resolveSafe(rel)
	if err != nil {
		return err
	}

	if strings.HasSuffix(rel, ".go") {
		formatted, err := format.Source([]byte(content))
		if err != nil {
			return fmt.Errorf("format generated %s: %w\n--- source ---\n%s", rel, err, content)
		}
		content = string(formatted)
	}

	_, statErr := os.Stat(full)
	exists := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}

	if exists && !w.Force {
		if skipIfExists {
			w.Report.Skipped = append(w.Report.Skipped, filepath.ToSlash(rel))
			return nil
		}
		return fmt.Errorf("file already exists: %s (use --force to overwrite)", filepath.ToSlash(rel))
	}

	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		return err
	}
	if filepath.Base(full) != ".gitkeep" {
		_ = os.Remove(filepath.Join(filepath.Dir(full), ".gitkeep"))
	}

	if exists {
		w.Report.Updated = append(w.Report.Updated, filepath.ToSlash(rel))
	} else {
		w.Report.Created = append(w.Report.Created, filepath.ToSlash(rel))
	}
	return nil
}

// WriteGenerated always overwrites managed auto-generated files (like bootstrap.go).
func (w *Writer) WriteGenerated(rel, content string) error {
	prev := w.Force
	w.Force = true
	err := w.WriteFile(rel, content, false)
	w.Force = prev
	return err
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (w *Writer) Checksum(rel string) (string, error) {
	full, err := w.resolveSafe(rel)
	if err != nil {
		return "", err
	}
	return fileSHA256(full)
}

func Render(name, tmplStr string, data any) (string, error) {
	t, err := template.New(name).Funcs(template.FuncMap{
		"pascal": ToPascal,
		"camel":  ToCamel,
		"snake":  ToSnake,
		"lower":  strings.ToLower,
		"plural": Plural,
	}).Parse(tmplStr)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute template %s: %w", name, err)
	}
	return buf.String(), nil
}
