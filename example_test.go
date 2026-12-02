package einvoice_test

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/shopspring/decimal"
	"github.com/speedata/einvoice"
)

// Read an invoice (CII or UBL) and check it against the business rules.
func ExampleParseXMLFile() {
	inv, err := einvoice.ParseXMLFile("testdata/cii/en16931/zugferd-en16931-einfach.xml")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Invoice:", inv.InvoiceNumber, "from", inv.Seller.Name)
	fmt.Println("Format:", inv.SchemaType)
	fmt.Println("Profile:", einvoice.ProfileName(inv.GuidelineSpecifiedDocumentContextParameter))
	fmt.Println("Amount due:", inv.DuePayableAmount.StringFixed(2), inv.InvoiceCurrencyCode)

	if err := inv.Validate(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("valid")
	// Output:
	// Invoice: 471102 from Lieferant GmbH
	// Format: ZUGFeRD/Factur-X
	// Profile: EN 16931
	// Amount due: 529.87 EUR
	// valid
}

// Validate returns a *ValidationError that lists the violated business
// rules. Warnings (violated recommendations) do not make Validate fail.
func ExampleValidationError() {
	inv, err := einvoice.ParseXMLFile("testdata/cii/en16931/zugferd-en16931-einfach.xml")
	if err != nil {
		log.Fatal(err)
	}

	// Remove the invoice number (BT-1), which is mandatory.
	inv.InvoiceNumber = ""

	err = inv.Validate()
	var valErr *einvoice.ValidationError
	if errors.As(err, &valErr) {
		for _, v := range valErr.Violations() {
			fmt.Printf("error %s: %s\n", v.Rule.Code, v.Text)
		}
	}
	for _, w := range inv.Warnings() {
		fmt.Printf("warning %s: %s\n", w.Rule.Code, w.Text)
	}
	// Output:
	// error BR-02: No invoice number found
}

// Build an invoice in code: fill in the lines, compute the VAT breakdown
// and the totals, validate and write it.
func Example_build() {
	issueDate := time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)

	inv := einvoice.Invoice{
		GuidelineSpecifiedDocumentContextParameter: einvoice.SpecEN16931, // BT-24
		SchemaType:          einvoice.CII,                       // written as CII
		InvoiceNumber:       "2026-0042",                        // BT-1
		InvoiceTypeCode:     einvoice.DocumentCommercialInvoice, // BT-3
		InvoiceDate:         issueDate,                          // BT-2
		OccurrenceDateTime:  issueDate.AddDate(0, 0, -3),        // BT-72
		InvoiceCurrencyCode: "EUR",                              // BT-5
		BuyerReference:      "PO-4711",                          // BT-10
		Seller: einvoice.Party{ // BG-4
			Name:              "Seller Ltd.",
			VATaxRegistration: "DE123456789",
			PostalAddress: &einvoice.PostalAddress{
				Line1:        "Main Street 1",
				City:         "Berlin",
				PostcodeCode: "10115",
				CountryID:    "DE",
			},
		},
		Buyer: einvoice.Party{ // BG-7
			Name: "Buyer Inc.",
			PostalAddress: &einvoice.PostalAddress{
				Line1:        "Market Square 5",
				City:         "Hamburg",
				PostcodeCode: "20095",
				CountryID:    "DE",
			},
		},
		PaymentMeans: []einvoice.PaymentMeans{{ // BG-16
			TypeCode:                               58, // SEPA credit transfer
			PayeePartyCreditorFinancialAccountIBAN: "DE02120300000000202051",
		}},
		SpecifiedTradePaymentTerms: []einvoice.SpecifiedTradePaymentTerms{{
			DueDate: issueDate.AddDate(0, 0, 14), // BT-9
		}},
		InvoiceLines: []einvoice.InvoiceLine{ // BG-25
			{
				LineID:                   "1",
				ItemName:                 "Consulting",
				BilledQuantity:           decimal.NewFromInt(8),
				BilledQuantityUnit:       "HUR", // hour
				NetPrice:                 decimal.NewFromInt(120),
				Total:                    decimal.NewFromInt(960),
				TaxTypeCode:              "VAT",
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromInt(19),
			},
			{
				LineID:                   "2",
				ItemName:                 "Manual",
				BilledQuantity:           decimal.NewFromInt(2),
				BilledQuantityUnit:       "C62", // piece
				NetPrice:                 decimal.RequireFromString("24.50"),
				Total:                    decimal.NewFromInt(49),
				TaxTypeCode:              "VAT",
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromInt(7),
			},
		},
	}

	// VAT breakdown (BG-23) first, then the totals (BG-22). The map holds
	// exemption reasons per VAT category, which this invoice does not need.
	inv.UpdateApplicableTradeTax(nil)
	inv.UpdateTotals()

	for _, tt := range inv.TradeTaxes {
		fmt.Printf("VAT %s%%: %s on %s\n", tt.Percent, tt.CalculatedAmount.StringFixed(2), tt.BasisAmount.StringFixed(2))
	}
	fmt.Println("Total:", inv.GrandTotal.StringFixed(2))

	if err := inv.Validate(); err != nil {
		log.Fatal(err)
	}

	var buf bytes.Buffer
	if err := inv.Write(&buf); err != nil {
		log.Fatal(err)
	}
	fmt.Println("written as", inv.SchemaType)
	// Output:
	// VAT 19%: 182.40 on 960.00
	// VAT 7%: 3.43 on 49.00
	// Total: 1194.83
	// written as ZUGFeRD/Factur-X
}

// Convert an invoice from CII to UBL by changing the SchemaType before
// writing it.
func ExampleInvoice_Write_ubl() {
	inv, err := einvoice.ParseXMLFile("testdata/cii/en16931/zugferd-en16931-einfach.xml")
	if err != nil {
		log.Fatal(err)
	}

	inv.SchemaType = einvoice.UBL
	var buf bytes.Buffer
	if err := inv.Write(&buf); err != nil {
		log.Fatal(err)
	}

	// Read the UBL document back.
	ubl, err := einvoice.ParseReader(&buf)
	if err != nil {
		log.Fatal(err)
	}
	if err := ubl.Validate(); err != nil {
		log.Fatal(err)
	}
	fmt.Println(ubl.SchemaType, ubl.InvoiceNumber, ubl.GrandTotal.StringFixed(2))
	// Output:
	// UBL 471102 529.87
}

// The specification identifier (BT-24) selects the profile. The Spec*
// constants hold the identifiers of the common profiles.
func ExampleProfileName() {
	for _, spec := range []einvoice.SpecificationID{
		einvoice.SpecFacturXBasic,
		einvoice.SpecXRechnung30,
		einvoice.SpecPEPPOLBilling30,
	} {
		inv := einvoice.Invoice{GuidelineSpecifiedDocumentContextParameter: spec}
		fmt.Printf("%s: level %d, XRechnung %t\n", einvoice.ProfileName(spec), inv.ProfileLevel(), inv.IsXRechnung())
	}
	// Output:
	// Factur-X Basic: level 3, XRechnung false
	// XRechnung 3.0: level 4, XRechnung true
	// PEPPOL BIS Billing 3.0: level 4, XRechnung false
}
