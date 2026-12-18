package einvoice

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// Tests for the terms that were not read or written (issue #226).

// replaceOnce replaces the first occurrence of each old string and fails if
// there is none.
func replaceOnce(t *testing.T, s string, oldnew ...string) string {
	t.Helper()
	for i := 0; i < len(oldnew); i += 2 {
		if !strings.Contains(s, oldnew[i]) {
			t.Fatalf("test data does not contain %q", oldnew[i])
		}
		s = strings.Replace(s, oldnew[i], oldnew[i+1], 1)
	}
	return s
}

func parseString(t *testing.T, xml string) *Invoice {
	t.Helper()
	inv, err := ParseReader(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

func writeString(t *testing.T, inv *Invoice) string {
	t.Helper()
	var buf bytes.Buffer
	if err := inv.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func violationCodes(inv *Invoice) []string {
	_ = inv.Validate()
	var codes []string
	for _, v := range inv.violations {
		codes = append(codes, v.Rule.Code)
	}
	return codes
}

func readTestFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const ciiTestFile = "testdata/cii/en16931/zugferd-en16931-einfach.xml"

func TestCIIRoundingAmount(t *testing.T) {
	inv := parseString(t, replaceOnce(t, readTestFile(t, ciiTestFile),
		"<ram:GrandTotalAmount>", "<ram:RoundingAmount>1.00</ram:RoundingAmount><ram:GrandTotalAmount>",
		"<ram:DuePayableAmount>529.87", "<ram:DuePayableAmount>530.87"))
	for _, step := range []string{"parsed", "written"} {
		if !inv.RoundingAmount.Equal(decimal.NewFromInt(1)) {
			t.Errorf("%s: RoundingAmount = %s, want 1", step, inv.RoundingAmount)
		}
		if err := inv.Validate(); err != nil {
			t.Errorf("%s: %v", step, err)
		}
		inv = parseString(t, writeString(t, inv))
	}
}

func TestCIILineAccountingReference(t *testing.T) {
	inv := parseString(t, replaceOnce(t, readTestFile(t, ciiTestFile),
		"</ram:SpecifiedLineTradeSettlement>",
		"<ram:ReceivableSpecifiedTradeAccountingAccount><ram:ID>4711</ram:ID></ram:ReceivableSpecifiedTradeAccountingAccount></ram:SpecifiedLineTradeSettlement>"))
	for _, step := range []string{"parsed", "written"} {
		if got := inv.InvoiceLines[0].ReceivableSpecifiedTradeAccountingAccount; got != "4711" {
			t.Errorf("%s: first line = %q, want 4711", step, got)
		}
		if got := inv.InvoiceLines[1].ReceivableSpecifiedTradeAccountingAccount; got != "" {
			t.Errorf("%s: second line = %q, want empty", step, got)
		}
		if err := inv.Validate(); err != nil {
			t.Errorf("%s: %v", step, err)
		}
		inv = parseString(t, writeString(t, inv))
	}

	inv.GuidelineSpecifiedDocumentContextParameter = SpecFacturXBasic
	if strings.Contains(writeString(t, inv), ">4711<") {
		t.Error("BT-133 is not part of the Basic profile")
	}
}

// The tax point date must be written once, the code for every VAT category.
func TestCIITaxPoint(t *testing.T) {
	date := time.Date(2018, 3, 5, 0, 0, 0, 0, time.UTC)
	inv := parseString(t, readTestFile(t, ciiTestFile))
	if len(inv.TradeTaxes) != 2 {
		t.Fatalf("got %d VAT categories, want 2", len(inv.TradeTaxes))
	}

	for i := range inv.TradeTaxes {
		inv.TradeTaxes[i].TaxPointDate = date
	}
	xml := writeString(t, inv)
	if got := strings.Count(xml, "<ram:TaxPointDate>"); got != 1 {
		t.Errorf("TaxPointDate written %d times, want 1", got)
	}
	parsed := parseString(t, xml)
	if !parsed.TradeTaxes[0].TaxPointDate.Equal(date) {
		t.Errorf("TaxPointDate = %v", parsed.TradeTaxes[0].TaxPointDate)
	}
	if err := parsed.Validate(); err != nil {
		t.Error(err)
	}

	for i := range inv.TradeTaxes {
		inv.TradeTaxes[i].TaxPointDate = time.Time{}
		inv.TradeTaxes[i].DueDateTypeCode = "29"
	}
	parsed = parseString(t, writeString(t, inv))
	for i := range parsed.TradeTaxes {
		if got := parsed.TradeTaxes[i].DueDateTypeCode; got != "29" {
			t.Errorf("DueDateTypeCode %d = %q, want 29", i, got)
		}
	}
	if err := parsed.Validate(); err != nil {
		t.Error(err)
	}

	parsed.TradeTaxes[0].TaxPointDate = date
	if codes := violationCodes(parseString(t, writeString(t, parsed))); !slices.Contains(codes, "BR-CO-03") {
		t.Errorf("got violations %v, want BR-CO-03", codes)
	}
}

func TestCIITaxPointDateInvalid(t *testing.T) {
	xml := replaceOnce(t, readTestFile(t, "testdata/cii/en16931/CII_example2.xml"),
		`<udt:DateString format="102">20130630`, `<udt:DateString format="102">2013-06-30`)
	if _, err := ParseReader(strings.NewReader(xml)); err == nil {
		t.Error("expected an error for an invalid tax point date")
	}
}

func TestUBLTaxPoint(t *testing.T) {
	date := time.Date(2025, 2, 28, 0, 0, 0, 0, time.UTC)
	for _, typeCode := range []CodeDocument{380, 381} {
		inv := newUBLBindingTestInvoice(typeCode)
		inv.TradeTaxes[0].TaxPointDate = date
		doc, parsed := writeAndParseUBL(t, inv)
		checkUBLOrder(t, doc)
		if got := elementText(t, doc, "cbc:TaxPointDate"); got != "2025-02-28" {
			t.Errorf("%d: TaxPointDate = %q", typeCode, got)
		}
		if !parsed.TradeTaxes[0].TaxPointDate.Equal(date) {
			t.Errorf("%d: parsed TaxPointDate = %v", typeCode, parsed.TradeTaxes[0].TaxPointDate)
		}
		if err := parsed.Validate(); err != nil {
			t.Errorf("%d: %v", typeCode, err)
		}
	}
}

// The code lists for BT-8 differ between CII and UBL. Without a billing
// period (BG-14) the InvoicePeriod has only the code, which is no violation of
// BR-CO-19.
func TestUBLTaxPointCode(t *testing.T) {
	for cii, ubl := range map[string]string{"5": "3", "29": "35", "72": "432"} {
		for _, typeCode := range []CodeDocument{380, 381} {
			for _, end := range []time.Time{{}, time.Date(2025, 2, 28, 0, 0, 0, 0, time.UTC)} {
				inv := newUBLBindingTestInvoice(typeCode)
				inv.TradeTaxes[0].DueDateTypeCode = cii
				inv.BillingSpecifiedPeriodEnd = end
				doc, parsed := writeAndParseUBL(t, inv)
				checkUBLOrder(t, doc)
				if got := elementText(t, doc, "cac:InvoicePeriod/cbc:DescriptionCode"); got != ubl {
					t.Errorf("DescriptionCode = %q, want %q", got, ubl)
				}
				if got := parsed.TradeTaxes[0].DueDateTypeCode; got != cii {
					t.Errorf("DueDateTypeCode = %q, want %q", got, cii)
				}
				if err := parsed.Validate(); err != nil {
					t.Error(err)
				}
			}
		}
	}

	// An empty period is still a violation.
	inv := newUBLBindingTestInvoice(380)
	inv.TradeTaxes[0].DueDateTypeCode = "5"
	xml := replaceOnce(t, writeString(t, inv), "<cbc:DescriptionCode>3</cbc:DescriptionCode>", "")
	if codes := violationCodes(parseString(t, xml)); !slices.Contains(codes, "BR-CO-19") {
		t.Errorf("got violations %v, want BR-CO-19", codes)
	}
}

// BT-7 and BT-8 survive the conversion from UBL to CII.
func TestUBLToCIITaxPoint(t *testing.T) {
	inv := parseString(t, readTestFile(t, "testdata/ubl/invoice/ubl-tc434-example2.xml"))
	inv.SchemaType = CII
	parsed := parseString(t, writeString(t, inv))
	if got := parsed.TradeTaxes[0].DueDateTypeCode; got != "5" {
		t.Errorf("DueDateTypeCode = %q, want 5", got)
	}

	inv = parseString(t, readTestFile(t, "testdata/ubl/invoice/ubl-tc434-example8.xml"))
	inv.SchemaType = CII
	xml := writeString(t, inv)
	if got := strings.Count(xml, `<udt:DateString format="102">20130630</udt:DateString>`); got != 1 {
		t.Errorf("tax point date written %d times, want 1", got)
	}
}
