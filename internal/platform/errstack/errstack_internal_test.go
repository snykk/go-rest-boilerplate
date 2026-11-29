package errstack

import "testing"

// modulePath keeps a file of the module, relative to the module root, and drops a file outside the module or
// in the HTTP middleware: internal/platform/httpserver and internal/platform/auth.
func TestModulePath(t *testing.T) {
	tCases := []struct {
		name     string
		file     string
		wantPath string
		wantKept bool
	}{
		{
			name:     "a module's file is kept relative to the module root",
			file:     moduleRoot() + "internal/modules/article/gateway/postgres/article_repo.go",
			wantPath: "internal/modules/article/gateway/postgres/article_repo.go",
			wantKept: true,
		},
		{
			name: "an httpserver file is dropped",
			file: moduleRoot() + "internal/platform/httpserver/middleware.go",
		},
		{
			name: "an auth file is dropped",
			file: moduleRoot() + "internal/platform/auth/middleware.go",
		},
		{
			name:     "a package whose name only starts with auth is kept",
			file:     moduleRoot() + "internal/platform/authz/policy.go",
			wantPath: "internal/platform/authz/policy.go",
			wantKept: true,
		},
		{
			name: "a file outside the module is dropped",
			file: "/usr/local/go/src/net/http/server.go",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			path, kept := modulePath(tc.file)

			if path != tc.wantPath || kept != tc.wantKept {
				t.Errorf("modulePath(%q) = %q, %v, want %q, %v", tc.file, path, kept, tc.wantPath, tc.wantKept)
			}
		})
	}
}
