package main

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestMinifyJS(t *testing.T) {
	tests := []struct {
		name, source, want string
	}{
		{"comments", "// header\n const value = 1; /* unused */\n value += 2;", "const value=1;value+=2;"},
		{"strings", `const s = "https://example.com/a b/*c*/";`, `const s="https://example.com/a b/*c*/";`},
		{"operators", "a + +b; c - -d; e / /a b/.exec(s);", "a+ +b;c- -d;e/ /a b/.exec(s);"},
		{"numbers", "const a = 1.5 + .5 + 1 .toString().length;", "const a=1.5+.5+1 .toString().length;"},
		{"ASI", "const f = () => {}\nconst g = 1\nreturn\n g;", "const f=()=>{};const g=1\nreturn\ng;"},
		{"comment ASI", "return /* line\n break */ value;", "return\nvalue;"},
		{"unicode ASI", "return\u2028value;", "return\nvalue;"},
		{"license", "// Copyright Example\n// License notice.\n\nconst x = 1;", "/*! Copyright Example License notice. */const x=1;"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := minifyJS(tt.source)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	for _, source := range []string{"/* unfinished", `const s = "unfinished`, "const r = /unfinished", "const t = `${1"} {
		if _, err := minifyJS(source); err == nil {
			t.Errorf("expected error for %q", source)
		}
	}
}

func TestMinifyJSSemantics(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is optional, used only to compare JavaScript execution in this test")
	}
	sources := []string{
		`(() => {
			let n = 1;
			n = n + +2; n = n - -3;
			n += 6 / 2; n /= 2;
			return [n, 1 .toString(), 1.5, .5, 1e-3];
		})()`,
		`(() => {
			const text = "https://example.com/a b/* c */";
			const escaped = 'quote\' and \\ slash';
			const regexp = /https?:\/\/[\w/]+/gi;
			if (text) /[/* ]/.test(text);
			return [text, escaped, regexp.test(text), /a b/.test("a b"), /ab/.source / 2];
		})()`,
		"(() => { const x = 'world'; return `hello  ${`nested ${ {value: '}'} .value} ${x}`}\n  end`; })()",
		`(() => {
			let x = 1
			x++
			++x
			function f() { return /* ASI
			*/ "unreachable"; }
			let async = 3
			async
			function g() { return 4 }
			const make = () => { return 5; }
			const other = () => 6
			return [x, f() === undefined, async, g(), make() + other()];
		})()`,
		`(() => {
			class Example {
				first() { return 1; }
				second() { return 2; }
			}
			let n = 0;
			do { n++; }
			while (n < 2);
			const obj = {}
			while (n < 3) { n++; }
			return [n, new Example().second(), {}
			instanceof Object, obj];
		})()`,
	}
	pairs := make([][2]string, 0, len(sources))
	for _, source := range sources {
		compact, err := minifyJS(source)
		if err != nil {
			t.Fatal(err)
		}
		pairs = append(pairs, [2]string{source, compact})
	}
	data, err := json.Marshal(pairs)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "-e", `
		const vm = require('vm');
		const pairs = JSON.parse(require('fs').readFileSync(0, 'utf8'));
		for (const [source, compact] of pairs) {
			const before = JSON.stringify(vm.runInNewContext(source));
			const after = JSON.stringify(vm.runInNewContext(compact));
			if (before !== after) throw new Error(before + ' != ' + after + '\n' + compact);
		}
	`)
	cmd.Stdin = strings.NewReader(string(data))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("JavaScript execution differs: %v\n%s", err, output)
	}
}
