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
	for _, line := range strings.Split(string(content), "\n") {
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
	for _, element := range strings.Split(rel, "/") {
		dir = filepath.Join(dir, element)
		if isModuleRoot(dir) {
			return true
		}
	}

	return false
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
}
