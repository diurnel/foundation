package foundation_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const allowedRequirement = "github.com/google/go-cmp"

// goMod is what the rules need from the go.mod of the core: its module path
// and the path of every module it requires.
type goMod struct {
	module   string
	requires []string
}

func readGoMod(t *testing.T) goMod {
	t.Helper()

	content, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatalf("reading go.mod: %v", err)
	}

	var mod goMod
	inRequireBlock := false
	for line := range strings.SplitSeq(string(content), "\n") {
		if comment := strings.Index(line, "//"); comment >= 0 {
			line = line[:comment]
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		switch {
		case inRequireBlock:
			if fields[0] == ")" {
				inRequireBlock = false
				continue
			}
			mod.requires = append(mod.requires, strings.Trim(fields[0], `"`))
		case fields[0] == "module" && len(fields) > 1:
			mod.module = strings.Trim(fields[1], `"`)
		case fields[0] == "require(" || (fields[0] == "require" && len(fields) > 1 && fields[1] == "("):
			inRequireBlock = true
		case fields[0] == "require" && len(fields) > 1:
			mod.requires = append(mod.requires, strings.Trim(fields[1], `"`))
		}
	}

	if mod.module == "" {
		t.Fatalf("go.mod declares no module path: the reading of go.mod is broken")
	}

	return mod
}

// isModuleRoot reports whether dir holds a go.mod of its own.
func isModuleRoot(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "go.mod"))
	return err == nil
}

// inNestedModule reports whether the directory rel, relative to the root of
// the core, lies in another module of the repository.
func inNestedModule(rel string) bool {
	dir := "."
	for element := range strings.SplitSeq(rel, "/") {
		dir = filepath.Join(dir, element)
		if isModuleRoot(dir) {
			return true
		}
	}

	return false
}

// suppressionDirectives returns the texts that make a comment silence a lint
// finding, for golangci-lint, staticcheck and gosec. Each one is assembled
// from two halves so that no line of this file holds a whole directive.
func suppressionDirectives() []string {
	return []string{
		"no" + "lint",
		"lint:" + "ignore",
		"lint:" + "file-ignore",
		"#no" + "sec",
	}
}

// suppressionIn returns the first suppression directive that text holds, and
// whether it holds one. The match is on the bare word, wherever it stands, so
// that neither a space after the comment marker nor a directive placed after
// other words escapes it.
func suppressionIn(text string) (string, bool) {
	for _, directive := range suppressionDirectives() {
		if strings.Contains(text, directive) {
			return directive, true
		}
	}

	return "", false
}

// suppression is a line of a Go file that holds a suppression directive.
type suppression struct {
	line      int
	directive string
}

// suppressionsIn returns the suppression directives of the Go file. Only the
// comments are searched when the file parses, so a string literal may spell a
// directive. A file that does not parse, such as a fixture meant not to
// compile, has every line searched whole instead of being left out.
func suppressionsIn(t *testing.T, file string) []suppression {
	t.Helper()

	var found []suppression

	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, file, nil, parser.ParseComments)
	if err != nil {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}

		for index, line := range strings.Split(string(content), "\n") {
			if directive, ok := suppressionIn(line); ok {
				found = append(found, suppression{line: index + 1, directive: directive})
			}
		}

		return found
	}

	for _, group := range parsed.Comments {
		for _, comment := range group.List {
			first := fset.Position(comment.Pos()).Line

			for index, line := range strings.Split(comment.Text, "\n") {
				if directive, ok := suppressionIn(line); ok {
					found = append(found, suppression{line: first + index, directive: directive})
				}
			}
		}
	}

	return found
}

func TestRepositoryRules(t *testing.T) {
	t.Run("MARSH-18 the non-test code of the core imports only the standard library", func(t *testing.T) {
		module := readGoMod(t).module
		fset := token.NewFileSet()
		inspected := 0

		err := filepath.WalkDir(".", func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if entry.IsDir() {
				switch {
				case file == ".":
					return nil
				case entry.Name() == ".git", entry.Name() == ".specs", isModuleRoot(file):
					return filepath.SkipDir
				}

				return nil
			}

			if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
				return nil
			}

			parsed, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			inspected++

			for _, spec := range parsed.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}

				if imported == module {
					continue
				}
				if rel, ok := strings.CutPrefix(imported, module+"/"); ok {
					if inNestedModule(path.Clean(rel)) {
						t.Errorf("%s imports %q, which is another module of the repository", file, imported)
					}
					continue
				}

				first, _, _ := strings.Cut(imported, "/")
				if strings.Contains(first, ".") {
					t.Errorf("%s imports %q, which is outside the standard library", file, imported)
				}
			}

			return nil
		})
		if err != nil {
			t.Fatalf("walking the core: %v", err)
		}

		if inspected == 0 {
			t.Fatalf("inspected no file: the walk of the core is broken")
		}
	})

	t.Run("PROTO-05 the go.mod of the core requires no module other than go-cmp", func(t *testing.T) {
		for _, required := range readGoMod(t).requires {
			if required != allowedRequirement {
				t.Errorf("go.mod requires %s; the core may require only %s", required, allowedRequirement)
			}
		}
	})

	t.Run("no Go file suppresses a lint finding", func(t *testing.T) {
		inspected := 0

		err := filepath.WalkDir(".", func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if entry.IsDir() {
				if entry.Name() == ".git" || entry.Name() == ".specs" {
					return filepath.SkipDir
				}

				return nil
			}

			if !strings.HasSuffix(file, ".go") {
				return nil
			}
			inspected++

			for _, found := range suppressionsIn(t, file) {
				t.Errorf("%s:%d: holds the suppression directive %q; a lint finding is fixed in the code", file, found.line, found.directive)
			}

			return nil
		})
		if err != nil {
			t.Fatalf("walking the repository: %v", err)
		}

		if inspected == 0 {
			t.Fatalf("inspected no file: the walk of the repository is broken")
		}
	})
}
