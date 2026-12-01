package einvoice

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// peppolRuleCodes validates the invoice and returns the set of violated rule
// codes.
func peppolRuleCodes(t *testing.T, inv *Invoice) map[string]bool {
	t.Helper()
	codes := map[string]bool{}
	err := inv.Validate()
	if err == nil {
		return codes
	}
	var valErr *ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("Expected ValidationError, got %T", err)
	}
	for _, v := range valErr.Violations() {
		codes[v.Rule.Code] = true
	}
	return codes
}

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// TestValidatePEPPOL_ModelRules covers the PEPPOL rules that are checked on
// the semantic model (R002 exception, R005, R006, R040..R042, R061, R080,
// R101, R110, R111, P0100, P0104..P0112).
func TestValidatePEPPOL_ModelRules(t *testing.T) {
	dec := decimal.RequireFromString

	tests := []struct {
		name   string
		modify func(inv *Invoice)
		rule   string
		want   bool
	}{
		// R002: several notes are allowed for German seller and buyer
		{"R002 two notes DE-DE", func(inv *Invoice) {
			inv.Notes = []Note{{Text: "a"}, {Text: "b"}}
		}, "PEPPOL-EN16931-R002", false},
		{"R002 two notes DE-NL", func(inv *Invoice) {
			inv.Notes = []Note{{Text: "a"}, {Text: "b"}}
			inv.Buyer.PostalAddress.CountryID = "NL"
		}, "PEPPOL-EN16931-R002", true},

		// R005
		{"R005 same currency", func(inv *Invoice) { inv.TaxCurrencyCode = "EUR" }, "PEPPOL-EN16931-R005", true},
		{"R005 other currency", func(inv *Invoice) { inv.TaxCurrencyCode = "SEK" }, "PEPPOL-EN16931-R005", false},

		// R006, R080
		{"R006 two invoiced objects", func(inv *Invoice) {
			inv.AdditionalReferencedDocument = []Document{
				{IssuerAssignedID: "A", TypeCode: "130"},
				{IssuerAssignedID: "B", TypeCode: "130"},
			}
		}, "PEPPOL-EN16931-R006", true},
		{"R006 one invoiced object", func(inv *Invoice) {
			inv.AdditionalReferencedDocument = []Document{
				{IssuerAssignedID: "A", TypeCode: "130"},
				{IssuerAssignedID: "B", TypeCode: "916"},
			}
		}, "PEPPOL-EN16931-R006", false},
		{"R080 two references with type code 50", func(inv *Invoice) {
			inv.AdditionalReferencedDocument = []Document{
				{IssuerAssignedID: "A", TypeCode: "50"},
				{IssuerAssignedID: "B", TypeCode: "50"},
			}
		}, "PEPPOL-EN16931-R080", true},

		// R061
		{"R061 direct debit without mandate", func(inv *Invoice) {
			inv.PaymentMeans = []PaymentMeans{{TypeCode: 59, PayerPartyDebtorFinancialAccountIBAN: "DE02120300000000202051"}}
		}, "PEPPOL-EN16931-R061", true},
		{"R061 direct debit with mandate", func(inv *Invoice) {
			inv.PaymentMeans = []PaymentMeans{{TypeCode: 59, PayerPartyDebtorFinancialAccountIBAN: "DE02120300000000202051"}}
			inv.SpecifiedTradePaymentTerms[0].DirectDebitMandateID = "MANDATE-1"
		}, "PEPPOL-EN16931-R061", false},
		{"R061 credit transfer", func(inv *Invoice) {
			inv.PaymentMeans = []PaymentMeans{{TypeCode: 58, PayeePartyCreditorFinancialAccountIBAN: "DE02120300000000202051"}}
		}, "PEPPOL-EN16931-R061", false},

		// R040..R042 on document level
		{"R040 amount matches", func(inv *Invoice) {
			inv.SpecifiedTradeAllowanceCharge = []AllowanceCharge{{BasisAmount: dec("100"), CalculationPercent: dec("10"), ActualAmount: dec("10")}}
		}, "PEPPOL-EN16931-R040", false},
		{"R040 amount within tolerance", func(inv *Invoice) {
			inv.SpecifiedTradeAllowanceCharge = []AllowanceCharge{{BasisAmount: dec("100"), CalculationPercent: dec("10"), ActualAmount: dec("10.02")}}
		}, "PEPPOL-EN16931-R040", false},
		{"R040 amount off", func(inv *Invoice) {
			inv.SpecifiedTradeAllowanceCharge = []AllowanceCharge{{BasisAmount: dec("100"), CalculationPercent: dec("10"), ActualAmount: dec("10.03")}}
		}, "PEPPOL-EN16931-R040", true},
		{"R041 percentage without base amount", func(inv *Invoice) {
			inv.SpecifiedTradeAllowanceCharge = []AllowanceCharge{{CalculationPercent: dec("10"), ActualAmount: dec("10")}}
		}, "PEPPOL-EN16931-R041", true},
		{"R041 percentage with base amount 0 from XML", func(inv *Invoice) {
			inv.SpecifiedTradeAllowanceCharge = []AllowanceCharge{{CalculationPercent: dec("10"), hasBasisAmount: true}}
		}, "PEPPOL-EN16931-R041", false},
		{"R042 base amount without percentage", func(inv *Invoice) {
			inv.SpecifiedTradeAllowanceCharge = []AllowanceCharge{{ChargeIndicator: true, BasisAmount: dec("100"), ActualAmount: dec("10")}}
		}, "PEPPOL-EN16931-R042", true},
		{"R042 amount only", func(inv *Invoice) {
			inv.SpecifiedTradeAllowanceCharge = []AllowanceCharge{{ActualAmount: dec("10")}}
		}, "PEPPOL-EN16931-R042", false},

		// R040 on line level
		{"R040 line allowance amount off", func(inv *Invoice) {
			inv.InvoiceLines[0].InvoiceLineAllowances = []AllowanceCharge{{BasisAmount: dec("1000"), CalculationPercent: dec("5"), ActualAmount: dec("40")}}
		}, "PEPPOL-EN16931-R040", true},
		{"R040 line charge amount matches", func(inv *Invoice) {
			inv.InvoiceLines[0].InvoiceLineCharges = []AllowanceCharge{{ChargeIndicator: true, BasisAmount: dec("1000"), CalculationPercent: dec("5"), ActualAmount: dec("50")}}
		}, "PEPPOL-EN16931-R040", false},

		// R101
		{"R101 line reference without type code", func(inv *Invoice) {
			inv.InvoiceLines[0].AdditionalReferencedDocumentID = "OBJ-1"
		}, "PEPPOL-EN16931-R101", true},
		{"R101 line reference with other type code", func(inv *Invoice) {
			inv.InvoiceLines[0].AdditionalReferencedDocumentID = "OBJ-1"
			inv.InvoiceLines[0].AdditionalReferencedDocumentTypeCode = "916"
		}, "PEPPOL-EN16931-R101", true},
		{"R101 line reference with type code 130", func(inv *Invoice) {
			inv.InvoiceLines[0].AdditionalReferencedDocumentID = "OBJ-1"
			inv.InvoiceLines[0].AdditionalReferencedDocumentTypeCode = "130"
		}, "PEPPOL-EN16931-R101", false},

		// R110, R111
		{"R110 line starts before invoice period", func(inv *Invoice) {
			inv.BillingSpecifiedPeriodStart = date(2024, 1, 10)
			inv.InvoiceLines[0].BillingSpecifiedPeriodStart = date(2024, 1, 9)
		}, "PEPPOL-EN16931-R110", true},
		{"R110 line starts on invoice period start", func(inv *Invoice) {
			inv.BillingSpecifiedPeriodStart = date(2024, 1, 10)
			inv.InvoiceLines[0].BillingSpecifiedPeriodStart = date(2024, 1, 10)
		}, "PEPPOL-EN16931-R110", false},
		{"R110 no invoice period", func(inv *Invoice) {
			inv.InvoiceLines[0].BillingSpecifiedPeriodStart = date(2024, 1, 9)
		}, "PEPPOL-EN16931-R110", false},
		{"R111 line ends after invoice period", func(inv *Invoice) {
			inv.BillingSpecifiedPeriodEnd = date(2024, 1, 31)
			inv.InvoiceLines[0].BillingSpecifiedPeriodEnd = date(2024, 2, 1)
		}, "PEPPOL-EN16931-R111", true},
		{"R111 line ends on invoice period end", func(inv *Invoice) {
			inv.BillingSpecifiedPeriodEnd = date(2024, 1, 31)
			inv.InvoiceLines[0].BillingSpecifiedPeriodEnd = date(2024, 1, 31)
		}, "PEPPOL-EN16931-R111", false},

		// P0100
		{"P0100 invoice type code not in profile", func(inv *Invoice) { inv.InvoiceTypeCode = 751 }, "PEPPOL-EN16931-P0100", true},
		{"P0100 credit note", func(inv *Invoice) { inv.InvoiceTypeCode = 381 }, "PEPPOL-EN16931-P0100", false},
		{"P0100 other business process", func(inv *Invoice) {
			inv.InvoiceTypeCode = 751
			inv.BPSpecifiedDocumentContextParameter = "urn:fdc:peppol.eu:2017:poacc:billing:05:1.0"
		}, "PEPPOL-EN16931-P0100", false},

		// P0112
		{"P0112 326 DE-DE", func(inv *Invoice) { inv.InvoiceTypeCode = 326 }, "PEPPOL-EN16931-P0112", false},
		{"P0112 326 DE-AT", func(inv *Invoice) {
			inv.InvoiceTypeCode = 326
			inv.Buyer.PostalAddress.CountryID = "AT"
		}, "PEPPOL-EN16931-P0112", true},
		{"P0112 384 SK-SK", func(inv *Invoice) {
			inv.InvoiceTypeCode = 384
			inv.Seller.PostalAddress.CountryID = "SK"
			inv.Seller.VATaxRegistration = "SK2020000000"
			inv.Buyer.PostalAddress.CountryID = "SK"
		}, "PEPPOL-EN16931-P0112", false},
		{"P0112 389 SK-SK", func(inv *Invoice) {
			inv.InvoiceTypeCode = 389
			inv.Seller.PostalAddress.CountryID = "SK"
			inv.Seller.VATaxRegistration = "SK2020000000"
			inv.Buyer.PostalAddress.CountryID = "SK"
		}, "PEPPOL-EN16931-P0112", true},

		// P0104..P0111
		{"P0106 VATEX-EU-IC with category E", func(inv *Invoice) {
			inv.TradeTaxes[0].ExemptionReasonCode = "vatex-eu-ic"
			inv.TradeTaxes[0].CategoryCode = "E"
		}, "PEPPOL-EN16931-P0106", true},
		{"P0106 VATEX-EU-IC with category K", func(inv *Invoice) {
			inv.TradeTaxes[0].ExemptionReasonCode = "VATEX-EU-IC"
			inv.TradeTaxes[0].CategoryCode = "K"
		}, "PEPPOL-EN16931-P0106", false},
		{"P0108 VATEX-EU-D with category Z", func(inv *Invoice) {
			inv.TradeTaxes[0].ExemptionReasonCode = "VATEX-EU-D"
		}, "PEPPOL-EN16931-P0108", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := createPEPPOLTestInvoice()
			inv.InvoiceDate = date(2024, 1, 31)
			tt.modify(inv)
			got := peppolRuleCodes(t, inv)[tt.rule]
			if got != tt.want {
				t.Errorf("violation %s = %v, want %v", tt.rule, got, tt.want)
			}
		})
	}
}

// TestValidatePEPPOL_AllowanceChargePresence checks that R040..R042 use the
// presence of BaseAmount in the parsed XML, not only its value.
func TestValidatePEPPOL_AllowanceChargePresence(t *testing.T) {
	data, err := os.ReadFile("testdata/peppol/valid/Allowance-example.xml")
	if err != nil {
		t.Fatal(err)
	}
	const base = `<cbc:BaseAmount currencyID="EUR">1000</cbc:BaseAmount>`
	if strings.Count(string(data), base) != 1 {
		t.Fatalf("fixture does not contain %s exactly once", base)
	}

	tests := []struct {
		name        string
		replacement string
		wantR040    bool
		wantR041    bool
	}{
		{"base amount 0", `<cbc:BaseAmount currencyID="EUR">0</cbc:BaseAmount>`, true, false},
		{"base amount missing", "", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			xml := strings.Replace(string(data), base, tt.replacement, 1)
			inv, err := ParseReader(strings.NewReader(xml))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			codes := peppolRuleCodes(t, inv)
			if codes["PEPPOL-EN16931-R040"] != tt.wantR040 {
				t.Errorf("R040 = %v, want %v", codes["PEPPOL-EN16931-R040"], tt.wantR040)
			}
			if codes["PEPPOL-EN16931-R041"] != tt.wantR041 {
				t.Errorf("R041 = %v, want %v", codes["PEPPOL-EN16931-R041"], tt.wantR041)
			}
		})
	}
}
