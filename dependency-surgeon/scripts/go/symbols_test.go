package main

import (
	"encoding/json"
	"testing"
)

func symbolsIn(t *testing.T, dir, importPath string) []Package {
	t.Helper()
	text, _ := surgeon(t, 0, "symbols", "--dir", dir, "--import-path", importPath)
	var res struct{ Packages []Package }
	if err := json.Unmarshal([]byte(text), &res); err != nil {
		t.Fatal(err)
	}
	return res.Packages
}

func TestSymbolsParselibSlice(t *testing.T) {
	got := symbolsIn(t, fixture(t, "app-fixed/app/internal/thirdparty/example.com/parselib"), "example.com/parselib")
	equal(t, "packages", got, []Package{{"example.com/parselib", []string{"ParseSize"}}})
}

func TestSymbolsMinilib(t *testing.T) {
	got := symbolsIn(t, fixture(t, "app-mit/lib"), "example.com/minilib")
	if len(got) != 1 || len(got[0].Symbols) != 23 {
		t.Fatalf("got %v, want one package with 23 symbols", got)
	}
	all := set{}
	all.add(got[0].Symbols...)
	for _, name := range []string{"Counter.Add", "Counter.Value", "Slugify", "isAlnum"} {
		equal(t, name, all[name], true)
	}
}

func TestSymbolsReceiverForms(t *testing.T) {
	tmp := t.TempDir()
	write(t, `package x

type Counter struct{}
type Set[T any] struct{}
type Pair[K, V any] struct{}

func (c *Counter) Add()     {}
func (c Counter) Value()    {}
func (s *Set[T]) Put(v T)   {}
func (p Pair[K, V]) First() {}
func (c Counter) init()     {}
func init()                 {}
func _()                    {}
func helper()               {}
`, tmp, "x.go")
	equal(t, "packages", symbolsIn(t, tmp, "example.com/x"), []Package{{"example.com/x",
		[]string{"Counter.Add", "Counter.Value", "Counter.init", "Pair.First", "Set.Put", "helper"}}})
}

func TestSymbolsSubPackages(t *testing.T) {
	tmp := t.TempDir()
	write(t, "package a\n\nfunc A() {}\n", tmp, "a.go")
	write(t, "package b\n\nfunc B() {}\n", tmp, "sub", "b.go")
	equal(t, "packages", symbolsIn(t, tmp, "example.com/a"), []Package{
		{"example.com/a", []string{"A"}}, {"example.com/a/sub", []string{"B"}}})
}

func TestSymbolsSkipsTests(t *testing.T) {
	tmp := t.TempDir()
	write(t, "package x\n\nfunc A() {}\n", tmp, "x.go")
	write(t, "package x\n\nfunc helper() {}\n", tmp, "x_test.go")
	equal(t, "packages", symbolsIn(t, tmp, "example.com/x"), []Package{{"example.com/x", []string{"A"}}})
}

func TestSymbolsBadArgs(t *testing.T) {
	surgeon(t, 2, "symbols", "--dir", ".")
	surgeon(t, 2, "symbols", "--import-path", "example.com/x")
}
