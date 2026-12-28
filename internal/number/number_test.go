package number_test

import (
	"testing"

	"github.com/andycondon/loremason/internal/number"
	"github.com/stretchr/testify/assert"
)

func TestFind(t *testing.T) {
	// The first number of each text, whole.
	for in, want := range map[string]string{
		"max 5 V": "5", "-4.5 V": "4.5", "max 1,5 V": "1,5", "1,000,000": "1,000,000", "1.250.000": "1.250.000",
		"1·5": "1·5", "1'250": "1'250", "1’250": "1’250", "1_250": "1_250",
		"1 250 ohm": "1 250", "1 2 V": "1 2", "1\u00a0250": "1\u00a0250", "1\u2009250": "1\u2009250",
		"1\u202f250": "1\u202f250", "1\u200b250": "1\u200b250",
		"max .5 V": ".5", "typ.5 V": "5",
		"1e3 ohm": "1e3", "1.5E-3": "1.5E-3", "10^3": "10^3", "10^-3": "10^-3", "10³": "10³", "10⁻³": "10⁻³",
		"1.5×10^-3 ohm": "1.5×10^-3", "1.5 x 10^3": "1.5 x 10^3", "1.5*10⁻³": "1.5*10⁻³", "1.5·10^−3": "1.5·10^−3",
		"1.5×10-3": "1.5×10-3", "1.5×10−3": "1.5×10−3", "1.5×103": "1.5×103",
		// spaced and unusual exponents
		"1.5 e3 ohm": "1.5 e3", "1.5e 3": "1.5e 3", "1.5\u00a0E\u2009-3": "1.5\u00a0E\u2009-3", "1.5 e - 3": "1.5 e - 3",
		"10 ^3 ohm": "10 ^3", "10^ (3)": "10^ (3)", "10 ³": "10 ³", "10 ⁻³": "10 ⁻³", "10**3": "10**3", "10 ** -3": "10 ** -3",
		"1.5 × 10 ^3 ohm": "1.5 × 10 ^3", "1.5×10**3": "1.5×10**3", "1.5×10e-3 ohm": "1.5×10e-3", "1.5 x 10 E 3": "1.5 x 10 E 3",
		"1.5∙10^-3": "1.5∙10^-3", "1.5•10^3": "1.5•10^3", "1.5×10 -3 ohm": "1.5×10 -3",
		// look-alike separators
		"1´250": "1´250", "1′250": "1′250", "1`250": "1`250", "1，5": "1，5", "1‚5": "1‚5", "1∙5": "1∙5", "1•5": "1•5",
		"1＇250": "1＇250", "1ʼ250": "1ʼ250", "1‛250": "1‛250", "1．5": "1．5",
		// two numbers
		"4.5, 5.5": "4.5", "4.5. 5": "4.5", "4.5...5.5": "4.5", "4.5..5.5": "4.5", "4.5-5.5": "4.5",
		"4.5 to 5.5": "4.5", "4 V 5": "4", "1/2 V": "1", "max 10 A": "10", "2 x 5 A": "2", "2 x 100 mA": "2",
	} {
		loc := number.Find(in, 0)
		if assert.NotNil(t, loc, "%q", in) {
			assert.Equal(t, want, in[loc[0]:loc[1]], "%q", in)
		}
	}
	assert.Nil(t, number.Find("no number.", 0))
}

func TestInOneForm(t *testing.T) {
	for _, in := range []string{"5", "4.5", "0.125", "1000"} {
		assert.True(t, number.InOneForm(in), "%q", in)
	}
	for _, in := range []string{".5", "5.", "1,5", "1 250", "1e3", "10^3", "1.2.3", "-5", ""} {
		assert.False(t, number.InOneForm(in), "%q", in)
	}
}

func TestFindFromAByte(t *testing.T) {
	// The offsets are into the whole text, and the point of "typ.5" follows a
	// letter that stands before from.
	assert.Equal(t, []int{4, 5}, number.Find("5 V 6", 3+1))
	assert.Equal(t, []int{4, 5}, number.Find("typ.5 V", 3))
	assert.Nil(t, number.Find("5 V", 1))
}

func TestBothReadings(t *testing.T) {
	for in, want := range map[string][2]string{
		"1,250": {"1.250", "1250"}, "1,000": {"1.000", "1000"}, "999,999": {"999.999", "999999"},
	} {
		decimal, grouped, ok := number.BothReadings(in)
		assert.True(t, ok, "%q", in)
		assert.Equal(t, want, [2]string{decimal, grouped}, "%q", in)
	}
	for _, in := range []string{"5", "1.250", "1,5", "0,125", "1234,567", "1,25", "1,000,000", "1,250.5", "1 250"} {
		decimal, grouped, ok := number.BothReadings(in)
		assert.False(t, ok, "%q", in)
		assert.Empty(t, decimal+grouped, "%q", in)
	}
}

func TestRewritten(t *testing.T) {
	for in, want := range map[string]string{
		"1,5": "1.5", "1 250": "1250", "1.250,5": "1250.5", ".5": "0.5", "1e3": "1000", "1.5×10^-3": "0.0015",
		"10³": "1000", "1e12": "1000000000000",
	} {
		as, ok := number.Rewritten(in)
		assert.True(t, ok, "%q", in)
		assert.Equal(t, want, as, "%q", in)
	}
	for _, in := range []string{"5", "1,250", "1,250e3", "1 2", "1·5", "1e13", "1,000,000,000,000,000,000,000,000"} {
		_, ok := number.Rewritten(in)
		assert.False(t, ok, "%q", in)
	}
}
