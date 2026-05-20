package realtime

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOriginPatterns(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{
			name: "drops empty entries and trims whitespace",
			in:   []string{"  ", ""},
			want: []string{},
		},
		{
			name: "extracts host from URL with scheme",
			in:   []string{"https://app.flodraw.local", "http://localhost:5173"},
			want: []string{"app.flodraw.local", "localhost:5173"},
		},
		{
			name: "passes raw host through unchanged",
			in:   []string{"localhost:5173"},
			want: []string{"localhost:5173"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := originPatterns(tc.in)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestOriginPatternsNilForEmptyInput(t *testing.T) {
	t.Parallel()
	assert.Nil(t, originPatterns(nil))
	assert.Nil(t, originPatterns([]string{}))
}
