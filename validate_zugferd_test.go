package einvoice

import (
	"testing"
	"time"
)

// TestValidateZUGFeRDGerman checks the warning ZF-DE-1 for a missing delivery
// date (issue #223).
func TestValidateZUGFeRDGerman(t *testing.T) {
	date := time.Date(2025, 2, 28, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		change func(inv *Invoice)
		want   bool
	}{
		{"EN 16931", func(*Invoice) {}, true},
		{"Basic WL", func(inv *Invoice) { inv.GuidelineSpecifiedDocumentContextParameter = SpecFacturXBasicWL }, true},
		{"Basic", func(inv *Invoice) { inv.GuidelineSpecifiedDocumentContextParameter = SpecFacturXBasic }, true},
		{"Extended", func(inv *Invoice) { inv.GuidelineSpecifiedDocumentContextParameter = SpecFacturXExtended }, true},
		{"Minimum", func(inv *Invoice) { inv.GuidelineSpecifiedDocumentContextParameter = SpecFacturXMinimum }, false},
		{"XRechnung", func(inv *Invoice) { inv.GuidelineSpecifiedDocumentContextParameter = SpecXRechnung30 }, false},
		{"PEPPOL", func(inv *Invoice) { inv.GuidelineSpecifiedDocumentContextParameter = SpecPEPPOLBilling30 }, false},
		{"built in code", func(inv *Invoice) { inv.SchemaType = SchemaTypeUnknown }, true},
		{"UBL", func(inv *Invoice) { inv.SchemaType = UBL }, false},
		{"seller not in Germany", func(inv *Invoice) { inv.Seller.PostalAddress.CountryID = "AT" }, false},
		{"seller without address", func(inv *Invoice) { inv.Seller.PostalAddress = nil }, false},
		{"credit note", func(inv *Invoice) { inv.InvoiceTypeCode = DocumentCreditNote }, true},
		{"prepayment invoice", func(inv *Invoice) { inv.InvoiceTypeCode = DocumentPrepaymentInvoice }, false},
		{"delivery date", func(inv *Invoice) { inv.OccurrenceDateTime = date }, false},
		{"period start", func(inv *Invoice) { inv.BillingSpecifiedPeriodStart = date }, false},
		{"period end", func(inv *Invoice) { inv.BillingSpecifiedPeriodEnd = date }, false},
		{"line period only", func(inv *Invoice) { inv.InvoiceLines[0].BillingSpecifiedPeriodStart = date }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := parseString(t, readTestFile(t, ciiTestFile))
			inv.OccurrenceDateTime = time.Time{}
			tc.change(inv)
			_ = inv.Validate()

			got := false
			for _, w := range inv.Warnings() {
				got = got || w.Rule.Code == "ZF-DE-1"
			}
			if got != tc.want {
				t.Errorf("warning ZF-DE-1 = %t, want %t", got, tc.want)
			}
			for _, v := range inv.violations {
				if v.Rule.Code == "ZF-DE-1" {
					t.Error("ZF-DE-1 must not be a violation")
				}
			}
		})
	}
}
