// Package skills embeds Buildkite skills for offline use.
package skills

import (
	"embed"
	"io/fs"
)

//go:embed skills/*/SKILL.md skills/*/references/* skills/*/examples/*
var content embed.FS

// FS returns a read-only filesystem with one directory per skill.
// For example, read buildkite-pipelines/SKILL.md with fs.ReadFile.
func FS() fs.FS {
	root, err := fs.Sub(content, "skills")
	if err != nil {
		panic(err)
	}
	return root
}
