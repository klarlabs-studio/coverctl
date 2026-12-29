package rustsrc

import (
	"reflect"
	"strings"
	"testing"
)

func TestTestModules(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []Range
	}{
		{name: "no test module", src: "pub fn a() {}\n"},
		{
			name: "module at the end of a file",
			src:  "pub fn a() {}\n\n#[cfg(test)]\nmod tests {\n    #[test]\n    fn t() {\n    }\n}\n",
			want: []Range{{3, 8}},
		},
		{
			name: "product code after the module stays",
			src:  "#[cfg(test)]\nmod tests {\n    fn t() {}\n}\npub fn a() {\n}\n",
			want: []Range{{1, 4}},
		},
		{
			name: "indented, public, with attributes and comments between",
			src:  "mod outer {\n    #[cfg(test)]\n    // why\n    #[allow(\n        clippy::unwrap_used\n    )]\n    pub(crate) mod support { // here\n        fn t() {}\n    } // mod support\n}\n",
			want: []Range{{2, 9}},
		},
		{
			name: "two modules",
			src:  "#[cfg(test)]\nmod a {\n}\n#[cfg(test)]\nmod b {}\n",
			want: []Range{{1, 3}, {4, 5}},
		},
		{name: "module in its own file", src: "#[cfg(test)]\nmod tests;\npub fn a() {\n}\n"},
		{name: "a single helper still counts", src: "#[cfg(test)]\nfn helper() {\n}\nmod m {\n}\n"},
		{
			name: "test together with another condition is test code",
			src:  "#[cfg(all(test, feature = \"x\"))]\nmod tests {\n}\n",
			want: []Range{{1, 3}},
		},
		{name: "not(test) still counts", src: "#[cfg(not(test))]\nmod real {\n}\n"},
		{name: "any(test, ...) is product code too", src: "#[cfg(any(test, feature = \"x\"))]\nmod real {\n}\n"},
		{
			name: "a brace in a raw string does not end the module",
			src:  "#[cfg(test)]\nmod tests {\n    const A: &str = r#\"\n}\n\"#;\n    const B: &str = \"\n}\n\";\n    /*\n}\n    */\n}\n",
			want: []Range{{1, 12}},
		},
		{
			name: "a module written in a string is not one",
			src:  "pub const FIXTURE: &str = r\"\n#[cfg(test)]\nmod tests {\n\";\npub fn a() {\n}\n",
		},
		{name: "a module written in a comment is not one", src: "/* /* nested */\n#[cfg(test)]\nmod tests {\n*/\npub fn a() {}\n"},
		{
			name: "quotes in character literals and lifetimes",
			src:  "fn q<'a>(x: &'a str) -> [char; 3] {\n    ['\"', '\\'', '\\u{22}']\n}\n#[cfg(test)]\nmod tests {\n}\n",
			want: []Range{{4, 6}},
		},
		{
			name: "windows line ends",
			src:  "#[cfg(test)]\r\nmod tests {\r\n    fn t() {}\r\n}\r\n",
			want: []Range{{1, 4}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := TestModules("src/lib.rs", []byte(tt.src))
			if err != nil {
				t.Fatalf("TestModules: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTestModulesNamesTheModuleWithoutAnEnd(t *testing.T) {
	_, err := TestModules("src/lib.rs", []byte("pub fn a() {}\n#[cfg(test)]\nmod tests {\n    fn t() {}\n  }\n"))
	if err == nil || !strings.Contains(err.Error(), "src/lib.rs:2") {
		t.Fatalf("want an error naming src/lib.rs:2, got %v", err)
	}
}
