// Package curriculum holds the exercises inside the program, so an installed
// raftgame can write them out wherever the player wants to work.
package curriculum

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The sources live under testdata so `go build ./...` and `go test ./...` skip
// the intentionally failing stubs.
//
//go:embed testdata/levels
var files embed.FS

const source = "testdata/levels"

// The exercises are their own dependency-free module in the player's folder.
// go.mod is written from here because an embedded one would end this module.
const goMod = "module raftgame-levels\n\ngo 1.27\n"

// Result lists what Init did, as paths relative to the target directory.
type Result struct {
	Written []string // created, or an acceptance test brought up to date
	Kept    []string // the player's own files, left untouched
}

// Init writes the exercises into dir. It never overwrites an exercise.go or a
// go.mod that already exists. Acceptance tests are refreshed, so running it
// again after an upgrade is safe. Reference solutions are not written out.
func Init(dir string) (Result, error) {
	var res Result
	if err := write(dir, "go.mod", []byte(goMod), false, &res); err != nil {
		return res, err
	}
	err := fs.WalkDir(files, source, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "solutions" {
				return fs.SkipDir
			}
			return nil
		}
		data, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(path, source+"/")
		return write(dir, rel, data, strings.HasSuffix(rel, "_test.go"), &res)
	})
	return res, err
}

// Solution returns the reference solution for a level, for the solvability test.
func Solution(slug string) ([]byte, error) {
	return files.ReadFile(source + "/solutions/" + slug + "/exercise.go")
}

func write(dir, rel string, data []byte, refresh bool, res *Result) error {
	path := filepath.Join(dir, filepath.FromSlash(rel))
	old, err := os.ReadFile(path)
	switch {
	case err == nil && !refresh:
		res.Kept = append(res.Kept, rel)
		return nil
	case err == nil && string(old) == string(data):
		return nil
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	res.Written = append(res.Written, rel)
	return nil
}
