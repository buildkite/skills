package skills_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/buildkite/skills"
)

func TestSkillFrontmatter(t *testing.T) {
	dirs, err := os.ReadDir("skills")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		t.Run(dir.Name(), func(t *testing.T) {
			data, err := fs.ReadFile(skills.FS(), dir.Name()+"/SKILL.md")
			if err != nil {
				t.Fatal(err)
			}
			text := strings.ReplaceAll(string(data), "\r\n", "\n")
			rest, opened := strings.CutPrefix(text, "---\n")
			header, _, closed := strings.Cut(rest, "\n---\n")
			if !opened || !closed {
				t.Fatal("missing YAML frontmatter delimiters")
			}

			// Check the repository's YAML subset: a plain name and a folded or quoted description.
			name, value, ok := strings.Cut(header, "\ndescription: ")
			if name != "name: "+dir.Name() || !ok {
				t.Fatalf("expected name: %s followed by description", dir.Name())
			}
			var description string
			if block, folded := strings.CutPrefix(value, ">\n"); folded {
				for _, line := range strings.Split(block, "\n") {
					if line != "" && !strings.HasPrefix(line, "  ") {
						t.Fatalf("invalid description indentation: %q", line)
					}
				}
				description = block
			} else if err := json.Unmarshal([]byte(value), &description); err != nil {
				t.Fatalf("expected a folded or double-quoted description: %v", err)
			}
			if strings.TrimSpace(description) == "" {
				t.Fatal("empty description")
			}
		})
	}
}

func TestEmbeddedContent(t *testing.T) {
	root := skills.FS()
	total := 0
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		_, relative, _ := strings.Cut(name, "/")
		dir := path.Dir(relative)
		if relative != "SKILL.md" && dir != "references" && dir != "examples" {
			t.Errorf("unexpected embedded file: %s", name)
		}
		data, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		switch strings.ToLower(path.Ext(name)) {
		case ".md", ".yml", ".yaml":
		default:
			t.Errorf("unexpected file type: %s", name)
		}
		if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
			t.Errorf("binary file: %s", name)
		}
		total += len(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	const limit = 512 * 1024
	if total > limit {
		t.Errorf("embedded %d bytes, limit %d", total, limit)
	}
}
