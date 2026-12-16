package capability

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// declaredCapabilities parses capability.go and returns every
// `Cap* Capability = "..."` constant as name -> wire value.
//
// This is the anti-drift anchor: the source of truth for "which constants
// exist" is the source file itself, so a newly added constant is picked up
// automatically — no hand-maintained expected list that can itself drift.
func declaredCapabilities(t *testing.T) map[string]string {
	t.Helper()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	src := filepath.Join(filepath.Dir(thisFile), "capability.go")

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, src, nil, 0)
	if err != nil {
		t.Fatalf("parse capability.go: %v", err)
	}

	out := map[string]string{}
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			// Only `Cap* Capability = "..."` specs.
			typ, ok := vs.Type.(*ast.Ident)
			if !ok || typ.Name != "Capability" {
				continue
			}
			if len(vs.Names) != 1 || len(vs.Values) != 1 {
				continue
			}
			name := vs.Names[0].Name
			if !strings.HasPrefix(name, "Cap") {
				continue
			}
			lit, ok := vs.Values[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				t.Fatalf("constant %s has non-string value", name)
			}
			val, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatalf("unquote %s value: %v", name, err)
			}
			if prev, dup := out[name]; dup {
				t.Fatalf("constant %s declared twice (values %q and %q)", name, prev, val)
			}
			out[name] = val
		}
	}
	if len(out) == 0 {
		t.Fatal("no Cap* Capability constants found in capability.go")
	}
	return out
}

// TestCanonical_MatchesDeclaredConstants proves the canonical universe
// contains EXACTLY the set of declared `Cap* Capability` constants:
// no forgotten constant, no slice entry without a constant, no duplicate
// wire value.
//
// How it fails on drift: adding `CapFoo Capability = "foo.bar"` without
// appending it to canonicalCapabilities makes the "declared but missing
// from universe" branch fail, naming the constant.
func TestCanonical_MatchesDeclaredConstants(t *testing.T) {
	declared := declaredCapabilities(t)

	byValue := map[string]string{} // wire value -> const name (dup detection)
	for name, val := range declared {
		if prev, dup := byValue[val]; dup {
			t.Fatalf("wire value %q shared by constants %s and %s", val, prev, name)
		}
		byValue[val] = name
	}

	universe := AllCapabilityStrings()
	if len(universe) != len(declared) {
		t.Fatalf("universe size %d != declared constants %d", len(universe), len(declared))
	}

	seen := map[string]bool{}
	for _, c := range universe {
		if seen[c] {
			t.Fatalf("duplicate capability in canonical universe: %q", c)
		}
		seen[c] = true
		if _, ok := byValue[c]; !ok {
			t.Fatalf("universe entry %q has no declared Cap* constant", c)
		}
	}
	for val, name := range byValue {
		if !seen[val] {
			t.Fatalf("constant %s (%q) is declared but MISSING from canonicalCapabilities", name, val)
		}
	}
}
