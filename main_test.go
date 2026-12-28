package main

import (
	"runtime/debug"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	cases := []struct {
		name       string
		ldflags    string
		buildInfo  *debug.BuildInfo
		wantString string
	}{
		{
			name:       "ldflags build wins",
			ldflags:    "v1.2.3-dirty",
			buildInfo:  &debug.BuildInfo{Main: debug.Module{Version: "v0.1.0"}},
			wantString: "v1.2.3-dirty",
		},
		{
			name:       "go install module version fallback",
			ldflags:    "dev",
			buildInfo:  &debug.BuildInfo{Main: debug.Module{Version: "v0.1.0"}},
			wantString: "v0.1.0",
		},
		{
			name:       "devel build info stays dev",
			ldflags:    "dev",
			buildInfo:  &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			wantString: "dev",
		},
		{
			name:       "missing build info stays dev",
			ldflags:    "dev",
			buildInfo:  nil,
			wantString: "dev",
		},
		{
			name:       "empty ldflags with build info uses module version",
			ldflags:    "",
			buildInfo:  &debug.BuildInfo{Main: debug.Module{Version: "v0.2.0"}},
			wantString: "v0.2.0",
		},
		{
			name:       "empty ldflags without build info defaults to dev",
			ldflags:    "",
			buildInfo:  nil,
			wantString: "dev",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveVersion(tc.ldflags, tc.buildInfo); got != tc.wantString {
				t.Fatalf("resolveVersion(%q, %+v) = %q, want %q", tc.ldflags, tc.buildInfo, got, tc.wantString)
			}
		})
	}
}
