package einvoice

import (
	"testing"
)

// TestCodeListRules checks that the EN 16931 code list rules (BR-CL-*) report
// codes outside the code lists in parsed CII and UBL invoices.
func TestCodeListRules(t *testing.T) {
	const (
		ciiEinfach = "testdata/cii/en16931/zugferd-en16931-einfach.xml"
		ciiExample = "testdata/cii/en16931/CII_example2.xml"
		ublExample = "testdata/ubl/invoice/ubl-tc434-example2.xml"
	)
	tests := []struct {
		name     string
		filename string
		old, new string
		want     string
		notWant  string
	}{
		{
			name:     "CII invoice currency",
			filename: ciiEinfach,
			old:      "<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>",
			new:      "<ram:InvoiceCurrencyCode>XYZ</ram:InvoiceCurrencyCode>",
			want:     "BR-CL-04",
		},
		{
			name:     "CII country",
			filename: ciiEinfach,
			old:      "<ram:CountryID>DE</ram:CountryID>",
			new:      "<ram:CountryID>XX</ram:CountryID>",
			want:     "BR-CL-14",
		},
		{
			name:     "CII unit code",
			filename: ciiEinfach,
			old:      `unitCode="H87"`,
			new:      `unitCode="ZZ9"`,
			want:     "BR-CL-23",
		},
		{
			name:     "CII line VAT category",
			filename: ciiEinfach,
			old:      "<ram:CategoryCode>S</ram:CategoryCode>",
			new:      "<ram:CategoryCode>Q</ram:CategoryCode>",
			want:     "BR-CL-18",
		},
		{
			// ZZZ is a charge reason (UNCL 7161), not an allowance reason
			// (UNCL 5189). The rule contexts select allowances and charges
			// by comparing udt:Indicator with false() and true(), which
			// needs goxpath to cast the element to xs:boolean.
			name:     "CII allowance reason code",
			filename: ciiExample,
			old:      "<ram:ReasonCode>95</ram:ReasonCode>",
			new:      "<ram:ReasonCode>ZZZ</ram:ReasonCode>",
			want:     "BR-CL-19",
			notWant:  "BR-CL-20",
		},
		{
			name:     "UBL document currency",
			filename: ublExample,
			old:      "<cbc:DocumentCurrencyCode>NOK</cbc:DocumentCurrencyCode>",
			new:      "<cbc:DocumentCurrencyCode>XYZ</cbc:DocumentCurrencyCode>",
			want:     "BR-CL-04",
		},
		{
			// The parser does not keep the currencyID of each amount, so
			// this can only be checked on the XML tree.
			name:     "UBL amount currencyID",
			filename: ublExample,
			old:      `<cbc:Amount currencyID="NOK">100.00</cbc:Amount>`,
			new:      `<cbc:Amount currencyID="XYZ">100.00</cbc:Amount>`,
			want:     "BR-CL-03",
		},
		{
			name:     "UBL payment means",
			filename: ublExample,
			old:      "<cbc:PaymentMeansCode>30</cbc:PaymentMeansCode>",
			new:      "<cbc:PaymentMeansCode>999</cbc:PaymentMeansCode>",
			want:     "BR-CL-16",
		},
		{
			// cbc:ChargeIndicator is "0" here, which casts to false.
			name:     "UBL allowance reason code",
			filename: ublExample,
			old:      "<cbc:AllowanceChargeReasonCode>88</cbc:AllowanceChargeReasonCode>",
			new:      "<cbc:AllowanceChargeReasonCode>ZZZ</cbc:AllowanceChargeReasonCode>",
			want:     "BR-CL-19",
			notWant:  "BR-CL-20",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := parseFixtureWithReplacement(t, tt.filename, tt.old, tt.new, 1)
			_ = inv.Validate()
			violations := inv.violations
			if !hasCode(violations, tt.want) {
				t.Errorf("violations = %v, want %s", violations, tt.want)
			}
			if tt.notWant != "" && hasCode(violations, tt.notWant) {
				t.Errorf("violations = %v, want no %s", violations, tt.notWant)
			}
		})
	}
}

// TestCodeListRulesExtendedSkipped checks that the EN 16931 code lists are
// not applied to the Extended profile, which may use codes outside them.
func TestCodeListRulesExtendedSkipped(t *testing.T) {
	inv := parseFixtureWithReplacement(t,
		"testdata/cii/extended/zf25-subline-nested.xml",
		"<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>",
		"<ram:InvoiceCurrencyCode>XYZ</ram:InvoiceCurrencyCode>", 1)
	_ = inv.Validate()
	if hasCode(inv.violations, "BR-CL-04") {
		t.Errorf("BR-CL-04 reported for the Extended profile: %v", inv.violations)
	}
}
