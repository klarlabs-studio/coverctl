package rustsrc

import (
	"reflect"
	"testing"
)

// What a literal or a comment holds is not code: a brace in it does not end a
// test module, and what follows it is still read.
func TestTestModulesIsNotFooledByLiterals(t *testing.T) {
	for name, body := range map[string]string{
		"a string":                        "    let s = \"\n}\n\";",
		"a string with an escaped quote":  "    let s = \"\\\"\n}\n\";",
		"a string before a string":        "    f(\"a\", \"\n}\n\");",
		"a raw string":                    "    let s = r\"\n}\n\";",
		"a raw string with hashes":        "    let s = r#\"a \"quoted\" word\n}\n\"#;",
		"a byte raw string":               "    let s = br#\"\"\n}\n\"#;",
		"an empty raw string":             "    let s = r\"\"; let t = \"\n}\n\";",
		"a word ending in r":              "    let my_r = 1; let s = \"x\\\"\n}\n\";",
		"r as a name":                     "    let r = [\"\n}\n\"];",
		"a quote as a character":          "    let c = '\"'; let s = \"\n}\n\";",
		"an escaped quote as a character": "    let c = '\\''; let d = '\"'; let s = \"\n}\n\";",
		"an escaped character":            "    let c = '\\n'; let s = \"\n}\n\";",
		"an escaped double quote":         "    let c = '\\\"'; let s = \"\n}\n\";",
		"two characters in a row":         "    let a = ['\\n','\"']; let s = \"\n}\n\";",
		"lifetimes":                       "    fn f<'a>(s: &'a str) -> &'a str { \"\n}\n\" }",
		"characters before a string":      "    let c = ('a', '{', \"\n}\n\");",
		"a nested comment":                "    /* a /* \" */\n}\n */",
		"a line comment":                  "    // \"\n    let s = \"\n}\n\";",
	} {
		src := "#[cfg(test)]\nmod t {\n" + body + "\n}\npub fn a() {}\n#[cfg(test)]\nmod u {\n}\n"
		got, err := TestModules("lib.rs", []byte(src))
		lines := countLines(src)
		want := []Range{{1, lines - 4}, {lines - 2, lines}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v %v, want %v", name, got, err, want)
		}
	}
}

func countLines(s string) int {
	n := 0
	for _, r := range s {
		if r == '\n' {
			n++
		}
	}
	return n
}

// Attributes and blank lines may stand between the condition and its module,
// over several lines; one that ends the file belongs to nothing.
func TestTestModulesReadsPastWhatStandsBeforeAModule(t *testing.T) {
	for name, tc := range map[string]struct {
		src  string
		want []Range
	}{
		"a blank line":                {"#[cfg(test)]\n\nmod t {\n}\n", []Range{{1, 4}}},
		"two attributes":              {"#[cfg(test)]\n#[allow(unused)]\n\n#[rustfmt::skip]\nmod t {\n}\n", []Range{{1, 6}}},
		"an attribute over lines":     {"#[cfg(test)]\n#[allow(\n    unused\n)]\nmod t {\n}\n", []Range{{1, 6}}},
		"nothing after the condition": {"pub fn a() {}\n#[cfg(test)]\n", nil},
	} {
		if got, err := TestModules("lib.rs", []byte(tc.src)); err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v %v, want %v", name, got, err, tc.want)
		}
	}
}
