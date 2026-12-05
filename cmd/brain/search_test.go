package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSearchArgs(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want searchArgs
	}{
		{"query only", []string{"retry"}, searchArgs{query: "retry", limit: 5}},
		{"query and limit", []string{"retry", "20"}, searchArgs{query: "retry", limit: 20}},
		{"project", []string{"--project", "billing", "retry"}, searchArgs{project: "billing", query: "retry", limit: 5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSearchArgs(tt.args)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseSearchArgsRefusesBadArguments(t *testing.T) {
	tests := map[string][]string{
		"nothing":          nil,
		"project only":     {"--project", "billing"},
		"project no slug":  {"--project"},
		"limit not number": {"retry", "many"},
		"limit zero":       {"retry", "0"},
		"too many":         {"retry", "5", "extra"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := parseSearchArgs(args)

			assert.ErrorContains(t, err, searchUsage)
		})
	}
}
