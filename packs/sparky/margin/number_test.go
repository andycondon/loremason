package margin

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHowToRewrite(t *testing.T) {
	for in, want := range map[string]string{
		"1,5": "1.5", "0,125": "0.125", "5,0": "5.0", "1234,567": "1234.567", "1 250": "1250", "1\u00a0250": "1250",
		"1'250": "1250", "1,000,000": "1000000", "1.250.000": "1250000", "1.250,5": "1250.5", "1,250.5": "1250.5",
		"1 250,5": "1250.5", ".5": "0.5", "1e3": "1000", "1.50e1": "15.0", "1,5e3": "1500", "10^3": "1000",
		"10⁻³": "0.001", "1.5×10^-3": "0.0015", "1.5 x 10³": "1500", "1.5·10^−3": "0.0015",
		"1.5 e3": "1500", "1.5e 3": "1500", "1.5 × 10 ^3": "1500", "1.5×10**3": "1500", "1.5•10^3": "1500",
		"10 ^3": "1000", "1.5∙10^-3": "0.0015",
	} {
		assert.Equal(t, `write "`+in+`" as `+want, howToRewrite(in), "%q", in)
	}
	assert.Equal(t, `"1,250" could be 1.250 or 1250: write 1.250 if the comma marks the decimals, or 1250 if it groups thousands`,
		howToRewrite("1,250"))
	assert.Contains(t, howToRewrite("1,000"), "could be 1.000 or 1000")
	// No sure reading: only the form.
	for _, in := range []string{
		"1 2", "0 250", "1'5", "1.2.3", "1,5.5", "1·5", "1,250e3", "1e99", "5²", "1.5×10-3", "1.5×103",
		"1,250 000", "1.5×10e-3", "1×10 e3", "1.5×10 -3",
		"1´250", "1′250", "1`250", "1，5", "1‚250", "1∙5", "1•5", "1＇250", "1ʼ250", "1‛250", "1．5",
	} {
		assert.Equal(t, `write "`+in+`" in digits, with a point for decimals, nothing between groups of digits and no exponent`,
			howToRewrite(in), "%q", in)
	}
}
