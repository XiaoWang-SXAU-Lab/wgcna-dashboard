package regutrace

import "testing"

func TestIndependentSiteCount(t *testing.T) {
	for _, tc := range []struct {
		sites []siteInterval
		want  int
	}{
		{[]siteInterval{{51, 56}, {52, 57}, {53, 58}}, 1},
		{[]siteInterval{{51, 56}, {51, 56}, {60, 65}}, 2},
		{[]siteInterval{{1, 100}, {1, 5}, {6, 10}}, 2},
		{nil, 0},
	} {
		if got := independentSiteCount(tc.sites); got != tc.want {
			t.Fatalf("got %d want %d", got, tc.want)
		}
	}
}
