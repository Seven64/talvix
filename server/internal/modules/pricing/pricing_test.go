package pricing

import (
	"slices"
	"testing"
)

func TestDistribute(t *testing.T) {
	for _, tc := range []struct {
		total        int64
		values, want []int64
	}{
		{100, []int64{100, 100, 100}, []int64{33, 33, 34}},
		{1, []int64{1, 1, 0}, []int64{0, 1, 0}}, // die letzte Position kann nichts tragen
		{300, []int64{100, 100, 100}, []int64{100, 100, 100}},
		{0, []int64{5, 5}, []int64{0, 0}},
		{2, []int64{1, 1, 1}, []int64{0, 1, 1}},
		{0, nil, nil},
	} {
		if got := Distribute(tc.total, tc.values); !slices.Equal(got, tc.want) {
			t.Errorf("Distribute(%d, %v) = %v, erwartet %v", tc.total, tc.values, got, tc.want)
		}
	}
}

func TestDiscount(t *testing.T) {
	if d, err := Discount(1000, 1000, 50); err != nil || d != 150 {
		t.Error(d, err)
	}
	if d, err := Discount(1000, 10000, 0); err != nil || d != 1000 {
		t.Error(d, err)
	}
	for _, tc := range [][3]int64{{1000, 10001, 0}, {1000, 10000, 1}, {1000, 0, 1001}} {
		if _, err := Discount(tc[0], tc[1], tc[2]); err == nil {
			t.Errorf("%v angenommen", tc)
		}
	}
}
