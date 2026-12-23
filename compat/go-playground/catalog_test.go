package playground_test

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/insei/valigo/internal/tags"
)

var update = flag.Bool("update", false, "update the generated compatibility documentation")

type upstreamCatalog struct {
	version    string
	validators []string
	aliases    []string
	structural []string
}

func TestCoverageDocument(t *testing.T) {
	upstream := readUpstreamCatalog(t)
	if len(upstream.validators) < 100 || len(upstream.aliases) == 0 || len(upstream.structural) == 0 {
		t.Fatalf("incomplete upstream catalog: %+v", upstream)
	}
	supported := make(map[string]bool)
	for _, name := range tags.SupportedRules() {
		supported[name] = true
	}
	all := make(map[string]bool)
	for _, name := range append(append(append([]string{}, upstream.validators...), upstream.aliases...), upstream.structural...) {
		all[name] = true
	}
	for name := range supported {
		if !all[name] {
			t.Errorf("valigo rule %q is absent from upstream %s", name, upstream.version)
		}
	}
	got := coverageDocument(upstream, supported)
	path := filepath.Join("..", "..", "docs", "features", "tags-coverage.md")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is outdated; run go test ./... -update in compat/go-playground", path)
	}
}

func readUpstreamCatalog(t *testing.T) upstreamCatalog {
	t.Helper()
	dir := moduleInfo(t, "{{.Dir}}")
	return upstreamCatalog{
		version:    moduleInfo(t, "{{.Version}}"),
		validators: readMapKeys(t, filepath.Join(dir, "baked_in.go"), "bakedInValidators", nil),
		aliases:    readMapKeys(t, filepath.Join(dir, "baked_in.go"), "bakedInAliases", nil),
		structural: readStructuralTags(t, dir),
	}
}

func moduleInfo(t *testing.T, format string) string {
	t.Helper()
	cmd := exec.Command("go", "list", "-m", "-f", format, "github.com/go-playground/validator/v10")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", cmd, err, out)
	}
	return strings.TrimSpace(string(out))
}

func readStructuralTags(t *testing.T, dir string) []string {
	t.Helper()
	constants := readConstants(t, filepath.Join(dir, "validator_instance.go"))
	keys := readMapKeys(t, filepath.Join(dir, "baked_in.go"), "restrictedTags", constants)
	return slices.DeleteFunc(keys, func(name string) bool {
		return name == constants["utf8HexComma"] || name == constants["utf8Pipe"]
	})
}

func readConstants(t *testing.T, path string) map[string]string {
	t.Helper()
	file := parseFile(t, path)
	constants := make(map[string]string)
	for _, declaration := range file.Decls {
		general, ok := declaration.(*ast.GenDecl)
		if !ok || general.Tok != token.CONST {
			continue
		}
		for _, specification := range general.Specs {
			values := specification.(*ast.ValueSpec)
			for i, name := range values.Names {
				if i >= len(values.Values) {
					continue
				}
				literal, ok := values.Values[i].(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					continue
				}
				value, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatalf("%s: %v", path, err)
				}
				constants[name.Name] = value
			}
		}
	}
	return constants
}

func readMapKeys(t *testing.T, path, variable string, constants map[string]string) []string {
	t.Helper()
	file := parseFile(t, path)
	var keys []string
	ast.Inspect(file, func(node ast.Node) bool {
		values, ok := node.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range values.Names {
			if name.Name != variable || i >= len(values.Values) {
				continue
			}
			mapping, ok := values.Values[i].(*ast.CompositeLit)
			if !ok {
				t.Fatalf("%s: %s isn't a map literal", path, variable)
			}
			for _, element := range mapping.Elts {
				entry := element.(*ast.KeyValueExpr)
				switch key := entry.Key.(type) {
				case *ast.BasicLit:
					value, err := strconv.Unquote(key.Value)
					if err != nil {
						t.Fatalf("%s: %v", path, err)
					}
					keys = append(keys, value)
				case *ast.Ident:
					value, ok := constants[key.Name]
					if !ok {
						t.Fatalf("%s: unknown constant %s", path, key.Name)
					}
					keys = append(keys, value)
				default:
					t.Fatalf("%s: unsupported map key %T", path, entry.Key)
				}
			}
		}
		return true
	})
	if len(keys) == 0 {
		t.Fatalf("%s: %s not found", path, variable)
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

func parseFile(t *testing.T, path string) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func coverageDocument(upstream upstreamCatalog, supported map[string]bool) []byte {
	type entry struct{ name, kind string }
	entries := make(map[string]entry)
	for _, item := range []struct {
		kind  string
		names []string
	}{{"structural", upstream.structural}, {"alias", upstream.aliases}, {"validator", upstream.validators}} {
		for _, name := range item.names {
			entries[name] = entry{name: name, kind: item.kind}
		}
	}
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	slices.Sort(names)
	tested := make(map[string]string)
	notes := make(map[string]string)
	for _, test := range differentialCases {
		if test.difference != "" {
			tested[test.rule] = "different"
			if notes[test.rule] != "" {
				notes[test.rule] += "; "
			}
			notes[test.rule] += test.difference
		} else if tested[test.rule] == "" {
			tested[test.rule] = "matched"
		}
	}
	var document strings.Builder
	document.WriteString("# go-playground/validator tag coverage\n\n")
	document.WriteString("Generated by `go test ./... -update` in `compat/go-playground`. Do not edit manually.\n\n")
	fmt.Fprintf(&document, "Upstream version: **%s**. The catalog contains %d built-in validators, %d aliases and %d structural tags.\n\n",
		upstream.version, len(upstream.validators), len(upstream.aliases), len(upstream.structural))
	document.WriteString("`matched` means that valid and invalid fixtures produce the same validation decision in both libraries. `different` is a confirmed semantic difference tracked by a differential test. A supported rule can be limited to particular field types; see [Rules from tags](tags.md).\n\n")
	document.WriteString("| Tag | Kind | valigo | Differential test | Notes |\n|---|---|---|---|---|\n")
	for _, name := range names {
		item := entries[name]
		status, result := "unsupported", "—"
		if supported[name] {
			status, result = "supported", "not yet"
			if tested[name] == "different" {
				status = "different"
			}
			if tested[name] != "" {
				result = tested[name]
			}
		}
		fmt.Fprintf(&document, "| `%s` | %s | %s | %s | %s |\n", item.name, item.kind, status, result, notes[name])
	}
	return []byte(document.String())
}
