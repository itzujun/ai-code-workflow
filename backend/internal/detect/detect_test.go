package detect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSuggest(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  Commands
	}{
		{"unknown", nil, Commands{}},
		{"go", map[string]string{"go.mod": ""}, Commands{"go mod tidy && gofmt -w .", "go build ./...", "go vet ./...", "go test ./...", "govulncheck ./..."}},
		{"pnpm", map[string]string{"pnpm-lock.yaml": "", "package.json": `{"scripts":{"build":"x","test":"y"}}`},
			Commands{"pnpm install --no-frozen-lockfile", "pnpm install --frozen-lockfile && pnpm run build", "", "pnpm run test", "pnpm audit --prod"}},
		{"broken package.json", map[string]string{"package.json": "{"}, Commands{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range c.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if got := Suggest(dir); got != c.want {
				t.Fatalf("got %+v", got)
			}
		})
	}
}
