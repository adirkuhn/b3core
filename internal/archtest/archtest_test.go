package archtest_test

import (
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/adirkuhn/b3core/internal/archtest"
)

const module = "github.com/adirkuhn/b3core"

func source(imports ...string) *fstest.MapFile {
	code := "package p\n"
	for _, path := range imports {
		code += "import _ \"" + path + "\"\n"
	}
	return &fstest.MapFile{Data: []byte(code)}
}

func TestCheckLayerRules(t *testing.T) {
	tests := []struct {
		name      string
		file      string
		imports   string
		forbidden bool
	}{
		{"domain to application", "domain/asset/a.go", module + "/application/asset", true},
		{"domain to infrastructure", "domain/asset/a.go", module + "/infrastructure/http", true},
		{"domain to internal", "domain/asset/a.go", module + "/internal/txctx", true},
		{"domain to layer root", "domain/asset/a.go", module + "/application", true},
		{"application to infrastructure", "application/asset/a.go", module + "/infrastructure/http", true},
		{"test files follow the rules", "domain/asset/a_test.go", module + "/infrastructure/http", true},

		{"domain to domain", "domain/asset/a.go", module + "/domain/events", false},
		{"domain to standard library", "domain/asset/a.go", "time", false},
		{"application to domain", "application/asset/a.go", module + "/domain/asset", false},
		{"application to internal", "application/asset/a.go", module + "/internal/eventrecord", false},
		{"infrastructure to application", "infrastructure/http/a.go", module + "/application/asset", false},
		{"similar folder name", "domain/asset/a.go", module + "/applications/x", false},
		{"same folder name in another module", "domain/asset/a.go", "example.com/other/infrastructure", false},
		{"testdata is ignored", "domain/testdata/a.go", module + "/infrastructure/http", false},

		{"bot domain to bot application", "tools/winbot/domain/risk/a.go", module + "/tools/winbot/application", true},
		{"bot domain to bot infrastructure", "tools/winbot/domain/risk/a.go", module + "/tools/winbot/infrastructure/mt5", true},
		{"bot application to bot infrastructure", "tools/winbot/application/a.go", module + "/tools/winbot/infrastructure/mt5", true},
		{"bot to the server", "tools/winbot/infrastructure/mt5/a.go", module + "/domain/chart", true},
		{"server to the bot", "domain/chart/a.go", module + "/tools/winbot/domain/market", true},
		{"bot application to bot domain", "tools/winbot/application/a.go", module + "/tools/winbot/domain/risk", false},
		{"bot infrastructure to bot application", "tools/winbot/infrastructure/mt5/a.go", module + "/tools/winbot/application", false},
		{"bot main to bot infrastructure", "tools/winbot/main.go", module + "/tools/winbot/infrastructure/mt5", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := archtest.Check(fstest.MapFS{tt.file: source(tt.imports)}, module)
			if err != nil {
				t.Fatalf("Check() error = %v", err)
			}
			var want []archtest.Violation
			if tt.forbidden {
				want = []archtest.Violation{{File: tt.file, Import: tt.imports}}
			}
			if !slices.Equal(got, want) {
				t.Errorf("Check() = %v, want %v", got, want)
			}
		})
	}
}

func TestCheckIncludesFilesWithBuildTags(t *testing.T) {
	file := source(module + "/infrastructure/http")
	file.Data = append([]byte("//go:build integration\n\n"), file.Data...)

	got, err := archtest.Check(fstest.MapFS{"domain/a.go": file}, module)
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if len(got) != 1 {
		t.Errorf("Check() = %v, want one violation", got)
	}
}

func TestCheckReportsUnparsableFiles(t *testing.T) {
	broken := &fstest.MapFile{Data: []byte("not go")}
	if _, err := archtest.Check(fstest.MapFS{"domain/a.go": broken}, module); err == nil {
		t.Error("Check() error = nil, want a parse error")
	}
}

func TestProjectRespectsLayers(t *testing.T) {
	root := os.DirFS("../..")
	for _, layer := range []string{"domain", "application", "infrastructure"} {
		if _, err := root.Open(layer); err != nil {
			t.Fatalf("layer folder missing, so the check would prove nothing: %v", err)
		}
	}
	violations, err := archtest.Check(root, module)
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	for _, v := range violations {
		t.Errorf("%s must not import %s", v.File, v.Import)
	}
}
