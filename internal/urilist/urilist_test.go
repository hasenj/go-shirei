package urilist

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{
			name: "empty and comments",
			raw:  "# comment\r\n\r\n# another\n",
			want: nil,
		},
		{
			name: "mixed line endings percent escapes plus and utf8",
			raw: "# dropped from file manager\r\n" +
				"file:///tmp/hello%20world.txt\r\n" +
				"file:///tmp/C++_notes%231.md\n" +
				"file:///tmp/caf%C3%A9.png\r\n" +
				"file://localhost/var/data/a%2Fb.bin\n" +
				"file:/etc/hosts\n" +
				"\x00\x00",
			want: []string{
				"/tmp/hello world.txt",
				"/tmp/C++_notes#1.md",
				"/tmp/café.png",
				"/var/data/a/b.bin",
				"/etc/hosts",
			},
		},
		{
			name: "filters remote hosts non-file schemes malformed and nul",
			raw: "file://fileserver/share/secret.txt\n" +
				"FILE://LOCALHOST/tmp/ok.txt\n" +
				"http://example.com/file.txt\n" +
				"https://example.com/file.txt\n" +
				"file:///tmp/bad%ZZescape.txt\n" +
				"file:///tmp/has%00nul.txt\n" +
				"file:relative/path.txt\n" +
				"file:///tmp/final.txt\x00",
			want: []string{
				"/tmp/ok.txt",
				"/tmp/final.txt",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Parse(tc.raw)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Parse(%q) = %#v, want %#v", tc.raw, got, tc.want)
			}
		})
	}
}
