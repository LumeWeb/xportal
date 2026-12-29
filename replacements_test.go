package xportal

import "testing"

func TestParseGoModReplacements(t *testing.T) {
	tests := []struct {
		name    string
		goMod   string
		want    [][2]string
		wantErr bool
	}{
		{
			name:  "simple replace",
			goMod: "module example.com/portal\n\ngo 1.22\n\nreplace go.sia.tech/siastorage => github.com/LumeWeb/sia-storage-go v0.0.0-20261227102629-191c1fe07e25\n",
			want: [][2]string{{
				"go.sia.tech/siastorage",
				"github.com/LumeWeb/sia-storage-go@v0.0.0-20261227102629-191c1fe07e25",
			}},
		},
		{
			name:  "versioned old side preserved",
			goMod: "module example.com/portal\n\ngo 1.22\n\nreplace example.com/foo v1.0.0 => example.com/bar v1.2.3\n",
			want:  [][2]string{{"example.com/foo@v1.0.0", "example.com/bar@v1.2.3"}},
		},
		{
			name:  "block syntax with comments",
			goMod: "module example.com/portal\n\ngo 1.22\n\nreplace (\n\t// pin the fork\n\tgo.sia.tech/siastorage => github.com/LumeWeb/sia-storage-go v0.1.0 // inline comment\n)\n",
			want:  [][2]string{{"go.sia.tech/siastorage", "github.com/LumeWeb/sia-storage-go@v0.1.0"}},
		},
		{
			name:  "local path replacements skipped",
			goMod: "module example.com/portal\n\ngo 1.22\n\nreplace (\n\texample.com/a => ../a\n\tgo.sia.tech/siastorage => github.com/LumeWeb/sia-storage-go v0.1.0\n)\n",
			want:  [][2]string{{"go.sia.tech/siastorage", "github.com/LumeWeb/sia-storage-go@v0.1.0"}},
		},
		{
			name:  "no replacements",
			goMod: "module example.com/portal\n\ngo 1.22\n",
			want:  nil,
		},
		{
			name:    "invalid go.mod",
			goMod:   "module example.com/portal\n\ngo 1.22\n\nreplace (\n\tunclosed entry\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseGoModReplacements([]byte(tt.goMod), "go.mod")
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseGoModReplacements() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %d replacements (%v), want %d", len(got), got, len(tt.want))
			}
			for i, w := range tt.want {
				if got[i].Old.String() != w[0] || got[i].New.String() != w[1] {
					t.Errorf("replacement[%d] = %q => %q, want %q => %q",
						i, got[i].Old.String(), got[i].New.String(), w[0], w[1])
				}
			}
		})
	}
}

func TestDropOverridden(t *testing.T) {
	tests := []struct {
		name      string
		inherited []Replace
		explicit  []Replace
		want      []ReplacementPath
	}{
		{
			name:      "versioned old side yields to bare explicit",
			inherited: []Replace{NewReplace("example.com/foo@v1.0.0", "example.com/bar@v9.0.0")},
			explicit:  []Replace{NewReplace("example.com/foo", "example.com/override@v3.0.0")},
			want:      nil,
		},
		{
			name:      "unrelated modules are kept",
			inherited: []Replace{NewReplace("example.com/baz", "example.com/qux@v2.0.0")},
			explicit:  []Replace{NewReplace("example.com/foo", "example.com/override@v3.0.0")},
			want:      []ReplacementPath{"example.com/baz"},
		},
		{
			name:      "differing old-side versions compose",
			inherited: []Replace{NewReplace("example.com/foo@v2.0.0", "example.com/bar@v9.0.0")},
			explicit:  []Replace{NewReplace("example.com/foo@v1.0.0", "example.com/override@v3.0.0")},
			want:      []ReplacementPath{"example.com/foo@v2.0.0"},
		},
		{
			name:      "identical versioned specs drop the inherited one",
			inherited: []Replace{NewReplace("example.com/foo@v1.0.0", "example.com/bar@v9.0.0")},
			explicit:  []Replace{NewReplace("example.com/foo@v1.0.0", "example.com/override@v3.0.0")},
			want:      nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dropOverridden(tt.inherited, tt.explicit)
			if len(got) != len(tt.want) {
				t.Fatalf("dropOverridden() kept %d replacements, want %d", len(got), len(tt.want))
			}
			for i, w := range tt.want {
				if got[i].Old != w {
					t.Errorf("replacement[%d] = %q, want %q", i, got[i].Old, w)
				}
			}
		})
	}
}
