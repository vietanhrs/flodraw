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
		{
			name: "falls back to raw entry when url.Parse yields empty host",
			// url.Parse("app.flodraw.local:5173") interprets this as
			// scheme="app.flodraw.local", opaque="5173", Host="". The
			// branch under test appends the raw input so a bare
			// host:port without a scheme still matches.
			in:   []string{"app.flodraw.local:5173"},
			want: []string{"app.flodraw.local:5173"},
		},
		{
			name: "mixed URL and bare host inputs",
			in:   []string{"https://prod.example.com", "staging:8080"},
			want: []string{"prod.example.com", "staging:8080"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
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
