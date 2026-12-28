package main

import (
	"strings"
	"testing"
)

// importText writes imports as "spec: name name; spec: name".
func importText(src string) string {
	var out []string
	for _, i := range jsImports([]byte(src)) {
		out = append(out, i.Spec+": "+strings.Join(i.Names, " "))
	}
	return strings.Join(out, "; ")
}

func TestJSImports(t *testing.T) {
	for _, tt := range [][2]string{
		{`import d from 'x'`, "x: default"},
		{`import * as ns from 'x'; ns.m(ns.k)`, "x: * m k"},
		{`import { a, b as c } from 'x'`, "x: a b"},
		{`import{a}from"x"`, "x: a"},
		{"import {\n  a,\n  b,\n} from 'x'", "x: a b"},
		{`import d, { a } from 'x'`, "x: default a"},
		{`import type { T } from 'x'`, "x: T"},
		{`import type T from 'x'`, "x: default"},
		{`import { type T, a } from 'x'`, "x: T a"},
		{`import 'x'`, "x: "},
		{`export { a } from 'x'`, "x: a"},
		{`export * from "x"`, "x: *"},
		{`const v = require('x'); v.m()`, "x: * m"},
		{`const a = require('x'), b = require('y'); b.n`, "x: *; y: * n"},
		{`const { a, b: c } = require('x')`, "x: a b"},
		{`const { a, ...rest } = require('x')`, "x: a *"},
		{`require('x').m`, "x: m"},
		{`const f = require('x').m; f.other`, "x: m"},
		{"use(require(`x`))", "x: *"},
		{`const m = await import('x')`, "x: *"},
		{"require(`x${y}`)", ""},
		{`import a from 'x'; import b from 'y'`, "x: default; y: default"},
		{`const re = /[/*]/; const v = require('x'); /* c */`, "x: *"},
		{"const re = /https?:\\/\\//, v = require('x')", "x: *"},
	} {
		equal(t, tt[0], importText(tt[0]), tt[1])
	}
}

func TestJSImportsIgnoreComments(t *testing.T) {
	equal(t, "imports", importText(`// const a = require('ghost');
/* import x from 'phantom' */
const { slugify } = require('minilib');
`), "minilib: slugify")
}

func TestJSImportsNamespaceMembers(t *testing.T) {
	equal(t, "imports", importText(`const m = require('minilib'); m.slugify('a'); m.truncate('b', 1);`), "minilib: * slugify truncate")
}

func TestJSImportsNotPlainString(t *testing.T) {
	equal(t, "imports", importText(`require('./plugins/' + name); import(path)`), "")
}

func TestPackageOf(t *testing.T) {
	for spec, want := range map[string][2]string{
		"minilib": {"minilib", ""}, "minilib/lib/text": {"minilib", "lib/text"},
		"@example/strkit/slug": {"@example/strkit", "slug"}, "@example/strkit": {"@example/strkit", ""},
		"./x": {}, "/abs": {}, "node:fs": {}, "fs": {}, "fs/promises": {}, "punycode/": {"punycode", ""},
	} {
		name, sub := packageOf(spec)
		equal(t, spec, [2]string{name, sub}, want)
	}
}

func TestJSImportsMultiline(t *testing.T) {
	equal(t, "imports", importText("import {\n  a,\n  b\n} from 'x'"), "x: a b")
	equal(t, "from on the next line", importText("import a\nfrom 'x'\nimport b from 'y'\nexport default a"), "x: default; y: default")
}

func TestJSImportsNestedTemplate(t *testing.T) {
	equal(t, "imports", importText("const t = `a ${`b ${x} // c`} // d`; const b = require('b1') // e"), "b1: *")
	equal(t, "braces", importText("const t = `a ${f({ k: '}' })} /*`; const b = require('b1')"), "b1: *")
}
