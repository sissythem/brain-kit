package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/provision"
)

func TestParseNewArgsTakesOptionsInAnyOrder(t *testing.T) {
	opts, err := parseNewArgs([]string{"--kind", "work", "acme", "--code-root", "/a", "--sync", "pr", "--code-root", "/b", "--default-profile", "load"})

	require.NoError(t, err)
	assert.Equal(t, provision.NewOptions{
		Name: "acme", Kind: compartment.KindWork, CodeRoots: []string{"/a", "/b"},
		Sync: compartment.SyncPR, DefaultProfile: compartment.ProfileLoad,
	}, opts)
}

func TestParseNewArgsRefusesBadOptions(t *testing.T) {
	tests := map[string]struct {
		args    []string
		wantErr string
	}{
		"unknown kind":            {[]string{"acme", "--kind", "hobby"}, "kind must be one of: work project personal"},
		"unknown sync":            {[]string{"acme", "--sync", "pull"}, "--sync must be push, pr or automerge: 'pull'"},
		"unknown default profile": {[]string{"acme", "--default-profile", "always"}, "--default-profile must be load or warn: 'always'"},
		"unknown option":          {[]string{"acme", "--colour", "blue"}, "unknown option for new: --colour"},
		"option without a value":  {[]string{"acme", "--kind"}, "--kind needs a value"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := parseNewArgs(tt.args)

			assert.EqualError(t, err, tt.wantErr)
		})
	}
}
