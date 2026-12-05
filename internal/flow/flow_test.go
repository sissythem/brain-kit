package flow

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sissythem/brain-kit/internal/compartment"
)

func TestRulesAreWordedForEachKind(t *testing.T) {
	tests := []struct {
		kind compartment.Kind
		want []string
	}{
		{compartment.KindWork, []string{"'acme' holds an employer's work.", "`source: acme (sanitised)`"}},
		{compartment.KindProject, []string{"'acme' holds a side project.", "`source: acme`"}},
		{compartment.KindPersonal, []string{"'acme' holds the user's own life and career."}},
		{compartment.KindUnset, []string{"'acme' has no kind set, so nothing may leave it", "brain new acme --kind <kind>"}},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			got, err := Rules("acme", tt.kind)

			require.NoError(t, err)
			for _, want := range tt.want {
				assert.Contains(t, got, want)
			}
			assert.NotContains(t, got, "{{")
			assert.NotRegexp(t, `\n$`, got)
		})
	}
}

func TestRulesForAnUnknownKindFail(t *testing.T) {
	_, err := Rules("acme", compartment.Kind("hobby"))

	assert.ErrorContains(t, err, `no flow rules for kind "hobby"`)
}
