// Package archtest checks that imports respect the project's layers.
package archtest

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

// forbidden maps each layer to the layers it must not import.
var forbidden = map[string][]string{
	"domain":      {"application", "infrastructure", "internal"},
	"application": {"infrastructure"},
}

// botTree holds the trading bot, a program of its own with the same layers.
// It and the server never import each other.
const botTree = "tools/winbot"

// Violation is an import that a layer is not allowed to have.
type Violation struct {
	File   string
	Import string
}

// Check returns every forbidden import found in the Go files of fsys, which
// must be the root of the given module. It reads the source directly, so files
// behind build tags are included.
func Check(fsys fs.FS, module string) ([]Violation, error) {
	var violations []Violation
	err := fs.WalkDir(fsys, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if isIgnored(file) {
				return fs.SkipDir
			}
			return nil
		}
		if path.Ext(file) != ".go" {
			return nil
		}
		tree, layer := layerOf(file)
		banned := forbidden[layer]
		imports, err := importsOf(fsys, file)
		if err != nil {
			return err
		}
		for _, imported := range imports {
			local, ok := strings.CutPrefix(imported, module+"/")
			if !ok {
				continue
			}
			importedTree, importedLayer := layerOf(local)
			if inBot(tree) != inBot(importedTree) || (importedTree == tree && slices.Contains(banned, importedLayer)) {
				violations = append(violations, Violation{File: file, Import: imported})
			}
		}
		return nil
	})
	return violations, err
}

func importsOf(fsys fs.FS, file string) ([]string, error) {
	source, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file, source, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parse imports: %w", err)
	}
	imports := make([]string, 0, len(parsed.Imports))
	for _, spec := range parsed.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("%s: unquote import %s: %w", file, spec.Path.Value, err)
		}
		imports = append(imports, imported)
	}
	return imports, nil
}

// layerOf names the tree of a path, the bot or the server (""), and its layer.
func layerOf(file string) (tree, layer string) {
	if rest, ok := strings.CutPrefix(file, botTree+"/"); ok {
		return botTree, topFolder(rest)
	}
	if file == botTree {
		return botTree, ""
	}
	return "", topFolder(file)
}

func inBot(tree string) bool { return tree == botTree }

func topFolder(file string) string {
	folder, _, _ := strings.Cut(file, "/")
	return folder
}

// isIgnored matches the folders that the Go toolchain skips, plus node_modules.
func isIgnored(dir string) bool {
	name := path.Base(dir)
	if name == "." {
		return false
	}
	return name == "testdata" || name == "vendor" || name == "node_modules" ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}
