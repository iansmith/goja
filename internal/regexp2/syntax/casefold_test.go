package syntax

import (
	"math/rand"
	"slices"
	"testing"
	"unicode"
)

func TestFoldingRunes(t *testing.T) {
	var want []rune
	for ch := rune(0); ch <= unicode.MaxRune; ch++ {
		if unicode.SimpleFold(ch) != ch {
			want = append(want, ch)
		}
	}
	if got := foldingRunes(); !slices.Equal(got, want) {
		t.Errorf("got %d characters, want %d", len(got), len(want))
	}
}

// addCaseEquivalences adds what looking at every character of the set does.
func TestAddCaseEquivalences(t *testing.T) {
	everyOne := func(c *CharSet, options RegexOptions) {
		for _, r := range slices.Clone(c.ranges) {
			for ch := r.First; ch <= r.Last; ch++ {
				for _, eq := range tryFindCaseEquivalences(ch, options) {
					c.ranges = append(c.ranges, SingleRange{First: eq, Last: eq})
				}
			}
		}
		c.canonicalize()
	}
	sets := map[string][]SingleRange{
		"dot":   {{0, '\n' - 1}, {'\n' + 1, '\r' - 1}, {'\r' + 1, 0x2027}, {0x202a, unicode.MaxRune}},
		"S":     NotECMASpaceClass().ranges,
		"W":     NotECMAWordClass().ranges,
		"not a": {{0, 'a' - 1}, {'a' + 1, unicode.MaxRune}},
		"a":     {{'a', 'a'}},
		"k":     {{'k', 'k'}},
		"all":   {{0, unicode.MaxRune}},
	}
	rnd := rand.New(rand.NewSource(1))
	for i := range 40 {
		var ranges []SingleRange
		for range 1 + rnd.Intn(4) {
			first := rnd.Int31n([]int32{0x250, 0x2200, 0x1f000}[i%3])
			ranges = append(ranges, SingleRange{first, first + rnd.Int31n(300)})
		}
		sets[string(rune('A'+i))+" random"] = ranges
	}
	for name, ranges := range sets {
		for _, options := range []RegexOptions{ECMAScript, ECMAScript | Unicode} {
			got, want := CharSet{ranges: slices.Clone(ranges)}, CharSet{ranges: slices.Clone(ranges)}
			got.canonicalize()
			want.canonicalize()
			got.addCaseEquivalences(options)
			everyOne(&want, options)
			if !slices.Equal(got.ranges, want.ranges) {
				t.Errorf("%s, options %v: got %d ranges, want %d", name, options, len(got.ranges), len(want.ranges))
			}
		}
	}
}
