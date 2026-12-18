package einvoice

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/beevik/etree"
	"github.com/shopspring/decimal"
)

// Child element sequences from the UBL 2.1 schemas, restricted to the
// elements the writer produces.
var (
	ublInvoiceSequence = []string{
		"cbc:CustomizationID", "cbc:ProfileID", "cbc:ID", "cbc:IssueDate", "cbc:DueDate",
		"cbc:InvoiceTypeCode", "cbc:Note", "cbc:TaxPointDate", "cbc:DocumentCurrencyCode", "cbc:TaxCurrencyCode",
		"cbc:AccountingCost", "cbc:BuyerReference", "cac:InvoicePeriod", "cac:OrderReference",
		"cac:BillingReference", "cac:DespatchDocumentReference", "cac:ReceiptDocumentReference",
		"cac:OriginatorDocumentReference", "cac:ContractDocumentReference",
		"cac:AdditionalDocumentReference", "cac:ProjectReference",
		"cac:AccountingSupplierParty", "cac:AccountingCustomerParty", "cac:PayeeParty",
		"cac:TaxRepresentativeParty", "cac:Delivery", "cac:PaymentMeans", "cac:PaymentTerms",
		"cac:AllowanceCharge", "cac:TaxTotal", "cac:LegalMonetaryTotal", "cac:InvoiceLine",
	}
	ublCreditNoteSequence = []string{
		"cbc:CustomizationID", "cbc:ProfileID", "cbc:ID", "cbc:IssueDate",
		"cbc:TaxPointDate", "cbc:CreditNoteTypeCode", "cbc:Note", "cbc:DocumentCurrencyCode", "cbc:TaxCurrencyCode",
		"cbc:AccountingCost", "cbc:BuyerReference", "cac:InvoicePeriod", "cac:OrderReference",
		"cac:BillingReference", "cac:DespatchDocumentReference", "cac:ReceiptDocumentReference",
		"cac:ContractDocumentReference", "cac:AdditionalDocumentReference",
		"cac:OriginatorDocumentReference", "cac:AccountingSupplierParty", "cac:AccountingCustomerParty", "cac:PayeeParty",
		"cac:TaxRepresentativeParty", "cac:Delivery", "cac:PaymentMeans", "cac:PaymentTerms",
		"cac:AllowanceCharge", "cac:TaxTotal", "cac:LegalMonetaryTotal", "cac:CreditNoteLine",
	}
	ublSequences = map[string][]string{
		"cac:Party": {
			"cbc:EndpointID", "cac:PartyIdentification", "cac:PartyName", "cac:PostalAddress",
			"cac:PartyTaxScheme", "cac:PartyLegalEntity", "cac:Contact",
		},
		// Elements the EN 16931 UBL binding allows for payee and tax representative
		"cac:PayeeParty":             {"cac:PartyIdentification", "cac:PartyName", "cac:PartyLegalEntity"},
		"cac:TaxRepresentativeParty": {"cac:PartyName", "cac:PostalAddress", "cac:PartyTaxScheme"},
		"cac:Price":                  {"cbc:PriceAmount", "cbc:BaseQuantity", "cac:AllowanceCharge"},
		"cac:PostalAddress": {
			"cbc:StreetName", "cbc:AdditionalStreetName", "cbc:CityName", "cbc:PostalZone",
			"cbc:CountrySubentity", "cac:AddressLine", "cac:Country",
		},
		"cac:InvoicePeriod":      {"cbc:StartDate", "cbc:EndDate", "cbc:DescriptionCode"},
		"cac:Contact":            {"cbc:Name", "cbc:Telephone", "cbc:ElectronicMail"},
		"cac:Delivery":           {"cbc:ActualDeliveryDate", "cac:DeliveryLocation", "cac:DeliveryParty"},
		"cac:DeliveryLocation":   {"cbc:ID", "cac:Address"},
		"cac:DeliveryParty":      {"cac:PartyName"},
		"cac:PartyLegalEntity":   {"cbc:RegistrationName", "cbc:CompanyID"},
		"cac:Attachment":         {"cbc:EmbeddedDocumentBinaryObject", "cac:ExternalReference"},
		"cac:TaxCategory":        {"cbc:ID", "cbc:Percent", "cbc:TaxExemptionReasonCode", "cbc:TaxExemptionReason", "cac:TaxScheme"},
		"cac:PaymentMandate":     {"cbc:ID", "cac:PayerFinancialAccount"},
		"cac:LegalMonetaryTotal": {"cbc:LineExtensionAmount", "cbc:TaxExclusiveAmount", "cbc:TaxInclusiveAmount", "cbc:AllowanceTotalAmount", "cbc:ChargeTotalAmount", "cbc:PrepaidAmount", "cbc:PayableRoundingAmount", "cbc:PayableAmount"},
		"cac:PaymentMeans": {
			"cbc:PaymentMeansCode", "cbc:PaymentDueDate", "cbc:PaymentID",
			"cac:CardAccount", "cac:PayeeFinancialAccount", "cac:PaymentMandate",
		},
		"cac:Item": {
			"cbc:Description", "cbc:Name", "cac:BuyersItemIdentification", "cac:SellersItemIdentification",
			"cac:StandardItemIdentification", "cac:OriginCountry", "cac:CommodityClassification",
			"cac:ClassifiedTaxCategory", "cac:AdditionalItemProperty",
		},
	}
)

// checkChildOrder reports an error if the children of elt are not in the
// order given by sequence or if a child is not part of sequence.
func checkChildOrder(t *testing.T, elt *etree.Element, sequence []string) {
	t.Helper()
	last := -1
	for _, child := range elt.ChildElements() {
		pos := slices.Index(sequence, child.FullTag())
		if pos < 0 {
			t.Errorf("%s: unexpected child %s", elt.GetPath(), child.FullTag())
			continue
		}
		if pos < last {
			t.Errorf("%s: %s is out of order (expected sequence %v)", elt.GetPath(), child.FullTag(), sequence)
		}
		last = pos
	}
}

// checkUBLOrder checks the element order of the document and of all
// descendants with a known sequence.
func checkUBLOrder(t *testing.T, doc *etree.Document) {
	t.Helper()
	root := doc.Root()
	if root.Tag == "CreditNote" {
		checkChildOrder(t, root, ublCreditNoteSequence)
	} else {
		checkChildOrder(t, root, ublInvoiceSequence)
	}
	for tag, sequence := range ublSequences {
		for _, elt := range root.FindElements("//" + tag) {
			checkChildOrder(t, elt, sequence)
		}
	}
	for _, elt := range root.FindElements("//cac:DeliveryLocation/cac:Address") {
		checkChildOrder(t, elt, ublSequences["cac:PostalAddress"])
	}
}

// newUBLBindingTestInvoice returns an invoice that uses most of the elements
// whose position or mapping in UBL is not obvious.
func newUBLBindingTestInvoice(typeCode CodeDocument) *Invoice {
	d := decimal.RequireFromString
	inv := &Invoice{
		SchemaType: UBL,
		GuidelineSpecifiedDocumentContextParameter: SpecXRechnung30,
		BPSpecifiedDocumentContextParameter:        "urn:fdc:peppol.eu:2017:poacc:billing:01:1.0",
		CreditorReferenceID:                        "DE98ZZZ09999999999",
		InvoiceNumber:                              "INV-185",
		InvoiceTypeCode:                            typeCode,
		InvoiceDate:                                time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC),
		InvoiceCurrencyCode:                        "EUR",
		BuyerReference:                             "04011000-12345-34",
		ReceivableSpecifiedTradeAccountingAccount:  "4711",
		SpecifiedProcuringProjectID:                "PRJ-1",
		AdditionalReferencedDocument: []Document{{
			IssuerAssignedID:       "ATT-1",
			Name:                   "Timesheet",
			URIID:                  "https://example.com/timesheet.pdf",
			AttachmentMimeCode:     "application/pdf",
			AttachmentFilename:     "timesheet.pdf",
			AttachmentBinaryObject: []byte("%PDF-1.4"),
		}},
		Seller: Party{
			Name: "Seller Legal Name GmbH",
			PostalAddress: &PostalAddress{
				Line1: "Hauptstraße 1", Line3: "Hinterhaus", City: "Berlin",
				PostcodeCode: "10115", CountrySubDivisionName: "Berlin", CountryID: "DE",
			},
			VATaxRegistration: "DE123456789",
			SpecifiedLegalOrganization: &SpecifiedLegalOrganization{
				ID: "HRB 12345", TradingBusinessName: "Seller Trading Name",
			},
			DefinedTradeContact: []DefinedTradeContact{{
				DepartmentName: "Accounting", PhoneNumber: "+49 30 1234", EMail: "billing@example.com",
			}},
			URIUniversalCommunication:       "billing@example.com",
			URIUniversalCommunicationScheme: "EM",
		},
		Buyer: Party{
			Name: "Buyer Legal Name AG",
			PostalAddress: &PostalAddress{
				Line1: "Marktplatz 2", City: "München", PostcodeCode: "80331", CountryID: "DE",
			},
			URIUniversalCommunication:       "buyer@example.com",
			URIUniversalCommunicationScheme: "EM",
		},
		PayeeTradeParty: &Party{Name: "Payee Factoring GmbH"},
		ShipTo: &Party{
			Name:     "Lager Nord",
			GlobalID: []GlobalID{{ID: "4000001000005", Scheme: "0088"}},
			PostalAddress: &PostalAddress{
				Line1: "Hafenstraße 5", City: "Hamburg", PostcodeCode: "20457", CountryID: "DE",
			},
		},
		OccurrenceDateTime: time.Date(2025, 2, 27, 0, 0, 0, 0, time.UTC),
		PaymentMeans: []PaymentMeans{{
			TypeCode: 59, Information: "SEPA-Lastschrift", PayerPartyDebtorFinancialAccountIBAN: "DE02500105170137075030",
		}},
		SpecifiedTradePaymentTerms: []SpecifiedTradePaymentTerms{{
			Description:          "Zahlbar innerhalb von 14 Tagen",
			DueDate:              time.Date(2025, 3, 15, 0, 0, 0, 0, time.UTC),
			DirectDebitMandateID: "MANDATE-1",
		}},
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator: false, ActualAmount: d("3.75"), Reason: "Rabatt",
				CategoryTradeTaxType: "VAT", CategoryTradeTaxCategoryCode: "S", CategoryTradeTaxRateApplicablePercent: d("19"),
			},
			{
				ChargeIndicator: true, ActualAmount: d("4.90"), Reason: "Versand",
				CategoryTradeTaxType: "VAT", CategoryTradeTaxCategoryCode: "S", CategoryTradeTaxRateApplicablePercent: d("19"),
			},
		},
		InvoiceLines: []InvoiceLine{{
			LineID: "1", ItemName: "Widget", ArticleNumber: "S-1", ArticleNumberBuyer: "B-1",
			BilledQuantity: d("3"), BilledQuantityUnit: "H87", NetPrice: d("12.49"), Total: d("37.47"),
			TaxCategoryCode: "S", TaxTypeCode: "VAT", TaxRateApplicablePercent: d("19"),
		}},
	}
	inv.UpdateApplicableTradeTax(nil)
	inv.UpdateTotals()
	return inv
}

func writeAndParseUBL(t *testing.T, inv *Invoice) (*etree.Document, *Invoice) {
	t.Helper()
	var buf bytes.Buffer
	if err := inv.Write(&buf); err != nil {
		t.Fatalf("Write: %v", err)
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(buf.Bytes()); err != nil {
		t.Fatalf("read written XML: %v", err)
	}
	parsed, err := ParseReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("ParseReader: %v", err)
	}
	return doc, parsed
}

func elementText(t *testing.T, doc *etree.Document, path string) string {
	t.Helper()
	elt := doc.Root().FindElement(path)
	if elt == nil {
		t.Errorf("missing element %s", path)
		return ""
	}
	return elt.Text()
}

// TestWriteUBLBinding checks the element order against the UBL 2.1 schema
// and the EN 16931 UBL syntax binding of the written document (issue #185).
func TestWriteUBLBinding(t *testing.T) {
	for _, tc := range []struct {
		name     string
		typeCode CodeDocument
	}{
		{"Invoice", 380},
		{"CreditNote", 381},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := newUBLBindingTestInvoice(tc.typeCode)
			doc, parsed := writeAndParseUBL(t, inv)
			checkUBLOrder(t, doc)

			// BT-27, BT-28, BT-44: legal names in PartyLegalEntity, trading name in PartyName
			if got := elementText(t, doc, "cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName"); got != "Seller Legal Name GmbH" {
				t.Errorf("seller RegistrationName = %q", got)
			}
			if got := elementText(t, doc, "cac:AccountingSupplierParty/cac:Party/cac:PartyName/cbc:Name"); got != "Seller Trading Name" {
				t.Errorf("seller PartyName = %q", got)
			}
			if got := elementText(t, doc, "cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName"); got != "Buyer Legal Name AG" {
				t.Errorf("buyer RegistrationName = %q", got)
			}
			if doc.Root().FindElement("cac:AccountingCustomerParty/cac:Party/cac:PartyName") != nil {
				t.Error("buyer without trading name must not have a PartyName")
			}
			// BT-59: payee name stays in PartyName
			if got := elementText(t, doc, "cac:PayeeParty/cac:PartyName/cbc:Name"); got != "Payee Factoring GmbH" {
				t.Errorf("payee PartyName = %q", got)
			}
			// BT-90: creditor identifier as SEPA party identifier of the payee
			if got := elementText(t, doc, "cac:PayeeParty/cac:PartyIdentification/cbc:ID[@schemeID='SEPA']"); got != "DE98ZZZ09999999999" {
				t.Errorf("payee SEPA identifier = %q", got)
			}
			if doc.Root().FindElement("cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification") != nil {
				t.Error("seller must not have a party identifier if there is a payee")
			}
			if doc.Root().FindElement("cac:PayeeParty/cac:PartyLegalEntity") != nil {
				t.Error("payee must not have a PartyLegalEntity")
			}
			// BT-70, BT-71, BG-15: deliver to information
			if got := elementText(t, doc, "cac:Delivery/cac:DeliveryParty/cac:PartyName/cbc:Name"); got != "Lager Nord" {
				t.Errorf("deliver to party name = %q", got)
			}
			if got := elementText(t, doc, "cac:Delivery/cac:DeliveryLocation/cbc:ID[@schemeID='0088']"); got != "4000001000005" {
				t.Errorf("deliver to location identifier = %q", got)
			}
			if got := elementText(t, doc, "cac:Delivery/cac:DeliveryLocation/cac:Address/cac:Country/cbc:IdentificationCode"); got != "DE" {
				t.Errorf("deliver to country = %q", got)
			}
			if doc.Root().FindElement("cac:Delivery/cac:DeliveryParty/cac:PostalAddress") != nil {
				t.Error("DeliveryParty must not contain a PostalAddress")
			}

			// BT-41: department as contact name
			if got := elementText(t, doc, "cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:Name"); got != "Accounting" {
				t.Errorf("seller contact name = %q", got)
			}

			// BT-9 and BT-89 are not part of PaymentTerms in UBL (UBL-CR-463, UBL-CR-453)
			if doc.Root().FindElement("cac:PaymentTerms/cbc:PaymentDueDate") != nil {
				t.Error("PaymentTerms must not contain PaymentDueDate")
			}
			if doc.Root().FindElement("cac:PaymentTerms/cbc:PaymentMeansID") != nil {
				t.Error("PaymentTerms must not contain PaymentMeansID")
			}
			dueDatePath, projectPath := "cbc:DueDate", "cac:ProjectReference/cbc:ID"
			if tc.typeCode == 381 {
				dueDatePath, projectPath = "cac:PaymentMeans/cbc:PaymentDueDate", "cac:AdditionalDocumentReference[cbc:DocumentTypeCode='50']/cbc:ID"
			}
			if got := elementText(t, doc, dueDatePath); got != "2025-03-15" {
				t.Errorf("%s = %q", dueDatePath, got)
			}
			if got := elementText(t, doc, projectPath); got != "PRJ-1" {
				t.Errorf("%s = %q", projectPath, got)
			}
			if got := elementText(t, doc, "cac:PaymentMeans/cac:PaymentMandate/cbc:ID"); got != "MANDATE-1" {
				t.Errorf("mandate ID = %q", got)
			}
			// BT-82: payment means text
			if got := doc.Root().FindElement("cac:PaymentMeans/cbc:PaymentMeansCode").SelectAttrValue("name", ""); got != "SEPA-Lastschrift" {
				t.Errorf("PaymentMeansCode/@name = %q", got)
			}

			// Round trip
			if parsed.Seller.Name != inv.Seller.Name {
				t.Errorf("seller name round trip: %q", parsed.Seller.Name)
			}
			if parsed.Seller.SpecifiedLegalOrganization == nil || parsed.Seller.SpecifiedLegalOrganization.TradingBusinessName != "Seller Trading Name" {
				t.Errorf("seller trading name round trip: %+v", parsed.Seller.SpecifiedLegalOrganization)
			}
			if parsed.Buyer.Name != inv.Buyer.Name {
				t.Errorf("buyer name round trip: %q", parsed.Buyer.Name)
			}
			if parsed.PayeeTradeParty == nil || parsed.PayeeTradeParty.Name != "Payee Factoring GmbH" {
				t.Errorf("payee round trip: %+v", parsed.PayeeTradeParty)
			}
			if parsed.CreditorReferenceID != "DE98ZZZ09999999999" {
				t.Errorf("creditor identifier round trip: %q", parsed.CreditorReferenceID)
			}
			if len(parsed.PayeeTradeParty.GlobalID) != 0 {
				t.Errorf("payee global IDs round trip: %+v", parsed.PayeeTradeParty.GlobalID)
			}
			if parsed.ShipTo == nil {
				t.Error("ShipTo round trip: nil")
			} else {
				if parsed.ShipTo.Name != "Lager Nord" {
					t.Errorf("ShipTo name round trip: %q", parsed.ShipTo.Name)
				}
				if len(parsed.ShipTo.GlobalID) != 1 || parsed.ShipTo.GlobalID[0] != inv.ShipTo.GlobalID[0] {
					t.Errorf("ShipTo global ID round trip: %+v", parsed.ShipTo.GlobalID)
				}
				if parsed.ShipTo.PostalAddress == nil || *parsed.ShipTo.PostalAddress != *inv.ShipTo.PostalAddress {
					t.Errorf("ShipTo address round trip: %+v", parsed.ShipTo.PostalAddress)
				}
			}
			if !parsed.OccurrenceDateTime.Equal(inv.OccurrenceDateTime) {
				t.Errorf("actual delivery date round trip: %v", parsed.OccurrenceDateTime)
			}
			if parsed.SpecifiedProcuringProjectID != "PRJ-1" {
				t.Errorf("project reference round trip: %q", parsed.SpecifiedProcuringProjectID)
			}
			if len(parsed.AdditionalReferencedDocument) != 1 {
				t.Errorf("additional documents round trip: got %d, want 1", len(parsed.AdditionalReferencedDocument))
			}
			if len(parsed.PaymentMeans) != 1 || parsed.PaymentMeans[0].Information != "SEPA-Lastschrift" {
				t.Errorf("payment means round trip: %+v", parsed.PaymentMeans)
			}
			if len(parsed.SpecifiedTradePaymentTerms) != 1 {
				t.Fatalf("payment terms round trip: got %d, want 1", len(parsed.SpecifiedTradePaymentTerms))
			}
			pt := parsed.SpecifiedTradePaymentTerms[0]
			if !pt.DueDate.Equal(inv.SpecifiedTradePaymentTerms[0].DueDate) || pt.DirectDebitMandateID != "MANDATE-1" || pt.Description != "Zahlbar innerhalb von 14 Tagen" {
				t.Errorf("payment terms round trip: %+v", pt)
			}

			if err := parsed.Validate(); err != nil {
				t.Errorf("Validate after round trip: %v", err)
			}
			for _, w := range parsed.Warnings() {
				t.Errorf("warning after round trip: %s %s", w.Rule.Code, w.Text)
			}
		})
	}
}

// TestParseUBLLegacyPartyNames checks that documents with the legal name only
// in PartyName (as written by earlier versions of this library) still parse.
func TestParseUBLLegacyPartyNames(t *testing.T) {
	inv := newUBLBindingTestInvoice(380)
	doc, _ := writeAndParseUBL(t, inv)
	party := doc.Root().FindElement("cac:AccountingCustomerParty/cac:Party")
	party.RemoveChild(party.FindElement("cac:PartyLegalEntity"))
	name := etree.NewElement("cac:PartyName")
	name.CreateElement("cbc:Name").SetText("Buyer Legal Name AG")
	party.InsertChildAt(party.FindElement("cac:PostalAddress").Index(), name)

	data, err := doc.WriteToBytes()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ParseReader: %v", err)
	}
	if parsed.Buyer.Name != "Buyer Legal Name AG" {
		t.Errorf("buyer name = %q", parsed.Buyer.Name)
	}
	if parsed.Buyer.SpecifiedLegalOrganization != nil {
		t.Errorf("buyer legal organization = %+v, want nil", parsed.Buyer.SpecifiedLegalOrganization)
	}
}

// TestWriteUBLCreditorIDWithoutPayee checks that the creditor identifier
// (BT-90) is a party identifier of the seller if there is no payee.
func TestWriteUBLCreditorIDWithoutPayee(t *testing.T) {
	inv := newUBLBindingTestInvoice(380)
	inv.PayeeTradeParty = nil
	inv.Seller.GlobalID = []GlobalID{{ID: "4000001123452", Scheme: "0088"}}
	doc, parsed := writeAndParseUBL(t, inv)

	if got := elementText(t, doc, "cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification/cbc:ID[@schemeID='SEPA']"); got != "DE98ZZZ09999999999" {
		t.Errorf("seller SEPA identifier = %q", got)
	}
	if parsed.CreditorReferenceID != "DE98ZZZ09999999999" {
		t.Errorf("creditor identifier round trip: %q", parsed.CreditorReferenceID)
	}
	if !slices.Equal(parsed.Seller.GlobalID, inv.Seller.GlobalID) {
		t.Errorf("seller global IDs round trip: %+v", parsed.Seller.GlobalID)
	}
	if err := parsed.Validate(); err != nil {
		t.Errorf("Validate after round trip: %v", err)
	}
}

// TestWriteUBLCardinality checks that data the UBL binding allows only once
// or not at all (as in the CII Extended profile) is reduced accordingly
// (issue #189).
func TestWriteUBLCardinality(t *testing.T) {
	d := decimal.RequireFromString
	for _, tc := range []struct {
		name     string
		typeCode CodeDocument
	}{
		{"Invoice", 380},
		{"CreditNote", 381},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := newUBLBindingTestInvoice(tc.typeCode)
			inv.Seller.DefinedTradeContact = append(inv.Seller.DefinedTradeContact, DefinedTradeContact{PersonName: "Second"})
			inv.Buyer.ID = []string{"B-LOCAL-1", "B-LOCAL-2"}
			inv.Buyer.GlobalID = []GlobalID{{ID: "4000001234567", Scheme: "0088"}}
			inv.PayeeTradeParty = &Party{
				Name:                       "Payee Factoring GmbH",
				ID:                         []string{"P-1", "P-2"},
				PostalAddress:              &PostalAddress{City: "Köln", CountryID: "DE"},
				VATaxRegistration:          "DE999999999",
				URIUniversalCommunication:  "payee@example.com",
				SpecifiedLegalOrganization: &SpecifiedLegalOrganization{ID: "HRB 999"},
				DefinedTradeContact:        []DefinedTradeContact{{PersonName: "Payee Contact"}},
			}
			inv.SellerTaxRepresentativeTradeParty = &Party{
				Name:                       "Tax Rep SARL",
				ID:                         []string{"TR-1"},
				PostalAddress:              &PostalAddress{City: "Paris", CountryID: "FR"},
				VATaxRegistration:          "FR12345678901",
				SpecifiedLegalOrganization: &SpecifiedLegalOrganization{ID: "RCS 1"},
				DefinedTradeContact:        []DefinedTradeContact{{PersonName: "Tax Rep Contact"}},
			}
			inv.SpecifiedTradePaymentTerms = append(inv.SpecifiedTradePaymentTerms, SpecifiedTradePaymentTerms{Description: "2 % Skonto bei Zahlung innerhalb von 7 Tagen"})
			inv.AdditionalReferencedDocument = append(inv.AdditionalReferencedDocument,
				Document{IssuerAssignedID: "DOC-916", TypeCode: "916", Name: "Delivery note"},
				Document{IssuerAssignedID: "OBJ-1", TypeCode: "130", ReferenceTypeCode: "AAB"},
				Document{IssuerAssignedID: "OBJ-2", TypeCode: "130", ReferenceTypeCode: "AAB"},
				Document{IssuerAssignedID: "TENDER-1", TypeCode: "50"},
			)
			// Gross price 14.00, allowance 2.00, charge 0.49: net price 12.49
			inv.InvoiceLines[0].GrossPrice = d("14")
			inv.InvoiceLines[0].AppliedTradeAllowanceCharge = []AllowanceCharge{
				{ActualAmount: d("2"), Reason: "Rabatt", CalculationPercent: d("10")},
				{ChargeIndicator: true, ActualAmount: d("0.49"), Reason: "Zuschlag"},
			}
			doc, parsed := writeAndParseUBL(t, inv)
			checkUBLOrder(t, doc)
			root := doc.Root()

			count := func(path string, want int) {
				t.Helper()
				if got := len(root.FindElements(path)); got != want {
					t.Errorf("%s: found %d, want %d", path, got, want)
				}
			}
			count("cac:AccountingSupplierParty/cac:Party/cac:Contact", 1)               // BG-6
			count("cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification", 1)   // UBL-SR-16
			count("cac:PayeeParty/cac:PartyIdentification/cbc:ID[@schemeID='SEPA']", 1) // BT-90
			count("cac:PayeeParty/cac:PartyIdentification", 2)                          // BT-60 + BT-90
			count("cac:PayeeParty/cac:PartyLegalEntity/cbc:RegistrationName", 0)        // UBL-CR-275
			count("cac:PaymentTerms/cbc:Note", 1)                                       // UBL-SR-05
			count("cac:AdditionalDocumentReference[cbc:DocumentTypeCode='130']", 1)     // UBL-SR-04
			count("cac:AdditionalDocumentReference[cbc:DocumentTypeCode='916']", 0)     // UBL-SR-43
			count("cac:OriginatorDocumentReference", 1)                                 // BT-17
			count("//cac:Price/cac:AllowanceCharge", 1)                                 // UBL-SR-37
			if got := elementText(t, doc, "cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification/cbc:ID[@schemeID='0088']"); got != "4000001234567" {
				t.Errorf("buyer identifier = %q, want the global identifier", got)
			}
			if got := elementText(t, doc, "cac:AdditionalDocumentReference/cbc:ID[@schemeID='AAB']"); got != "OBJ-1" {
				t.Errorf("invoiced object identifier = %q", got)
			}
			if got := elementText(t, doc, "cac:PaymentTerms/cbc:Note"); got != "Zahlbar innerhalb von 14 Tagen\n2 % Skonto bei Zahlung innerhalb von 7 Tagen" {
				t.Errorf("payment terms = %q", got)
			}
			priceAC := root.FindElement("//cac:Price/cac:AllowanceCharge")
			if got := priceAC.FindElement("cbc:Amount").Text(); got != "1.51" {
				t.Errorf("price discount = %s, want 1.51", got)
			}
			if got := priceAC.FindElement("cbc:BaseAmount").Text(); got != "14" {
				t.Errorf("price base amount = %s, want 14", got)
			}
			if priceAC.FindElement("cbc:AllowanceChargeReason") != nil || priceAC.FindElement("cbc:MultiplierFactorNumeric") != nil {
				t.Error("combined price allowance must not have a reason or multiplier")
			}

			// Round trip of the reduced data
			var tender, object *Document
			for i := range parsed.AdditionalReferencedDocument {
				switch parsed.AdditionalReferencedDocument[i].TypeCode {
				case "50":
					tender = &parsed.AdditionalReferencedDocument[i]
				case "130":
					object = &parsed.AdditionalReferencedDocument[i]
				}
			}
			if tender == nil || tender.IssuerAssignedID != "TENDER-1" {
				t.Errorf("tender reference round trip: %+v", tender)
			}
			if object == nil || object.IssuerAssignedID != "OBJ-1" || object.ReferenceTypeCode != "AAB" {
				t.Errorf("invoiced object round trip: %+v", object)
			}
			if !parsed.InvoiceLines[0].GrossPrice.Equal(d("14")) {
				t.Errorf("gross price round trip: %s", parsed.InvoiceLines[0].GrossPrice)
			}

			if err := parsed.Validate(); err != nil {
				t.Errorf("Validate after round trip: %v", err)
			}
			for _, w := range parsed.Warnings() {
				t.Errorf("warning after round trip: %s %s", w.Rule.Code, w.Text)
			}
		})
	}
}

// TestParseUBLDelivery checks that the deliver to information (BG-13) is read
// from DeliveryLocation as well as from a DeliveryParty with a complete
// party, as written by earlier versions of this library.
func TestParseUBLDelivery(t *testing.T) {
	inv, err := ParseXMLFile("testdata/ubl/invoice/ubl-tc434-example8.xml")
	if err != nil {
		t.Fatalf("ParseXMLFile: %v", err)
	}
	if inv.ShipTo == nil || inv.ShipTo.PostalAddress == nil {
		t.Fatalf("ShipTo = %+v, want deliver to address", inv.ShipTo)
	}
	if got := inv.ShipTo.PostalAddress.CountryID; got != "NL" {
		t.Errorf("deliver to country = %q, want NL", got)
	}
	if got := inv.ShipTo.PostalAddress.City; got != "ONDERNEMERSTAD" {
		t.Errorf("deliver to city = %q, want ONDERNEMERSTAD", got)
	}

	legacy := newUBLBindingTestInvoice(380)
	doc, _ := writeAndParseUBL(t, legacy)
	delivery := doc.Root().FindElement("cac:Delivery")
	delivery.RemoveChild(delivery.FindElement("cac:DeliveryLocation"))
	party := delivery.FindElement("cac:DeliveryParty")
	partyID := etree.NewElement("cac:PartyIdentification")
	partyID.CreateElement("cbc:ID").SetText("LOC-1")
	party.InsertChildAt(0, partyID)
	addr := party.CreateElement("cac:PostalAddress")
	addr.CreateElement("cbc:CityName").SetText("Hamburg")
	addr.CreateElement("cac:Country").CreateElement("cbc:IdentificationCode").SetText("DE")

	data, err := doc.WriteToBytes()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ParseReader: %v", err)
	}
	if parsed.ShipTo == nil {
		t.Fatal("legacy ShipTo: nil")
	}
	if parsed.ShipTo.Name != "Lager Nord" || !slices.Equal(parsed.ShipTo.ID, []string{"LOC-1"}) {
		t.Errorf("legacy ShipTo = %+v", parsed.ShipTo)
	}
	if parsed.ShipTo.PostalAddress == nil || parsed.ShipTo.PostalAddress.City != "Hamburg" {
		t.Errorf("legacy ShipTo address = %+v", parsed.ShipTo.PostalAddress)
	}
}

// TestWriteNotSubjectToVATAllowanceCharge checks that document level
// allowances and charges with category O have no VAT rate (BR-O-6, BR-O-7).
func TestWriteNotSubjectToVATAllowanceCharge(t *testing.T) {
	for _, schema := range []CodeSchemaType{UBL, CII} {
		inv := newUBLBindingTestInvoice(380)
		inv.SchemaType = schema
		inv.GuidelineSpecifiedDocumentContextParameter = SpecEN16931
		inv.InvoiceLines[0].TaxCategoryCode = "O"
		inv.InvoiceLines[0].TaxRateApplicablePercent = decimal.Zero
		inv.Seller.VATaxRegistration = ""
		inv.AdditionalReferencedDocument = nil
		for i := range inv.SpecifiedTradeAllowanceCharge {
			inv.SpecifiedTradeAllowanceCharge[i].CategoryTradeTaxCategoryCode = "O"
			inv.SpecifiedTradeAllowanceCharge[i].CategoryTradeTaxRateApplicablePercent = decimal.Zero
		}
		inv.UpdateApplicableTradeTax(map[string]string{"O": "Not subject to VAT"})
		inv.UpdateTotals()

		var buf bytes.Buffer
		if err := inv.Write(&buf); err != nil {
			t.Fatalf("Write: %v", err)
		}
		doc := etree.NewDocument()
		if err := doc.ReadFromBytes(buf.Bytes()); err != nil {
			t.Fatal(err)
		}
		path := "//cac:AllowanceCharge/cac:TaxCategory/cbc:Percent"
		if schema == CII {
			path = "//ram:SpecifiedTradeAllowanceCharge/ram:CategoryTradeTax/ram:RateApplicablePercent"
		}
		if elts := doc.FindElements(path); len(elts) > 0 {
			t.Errorf("schema %v: found %d VAT rates for category O allowances/charges", schema, len(elts))
		}
		parsed, err := ParseReader(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatalf("ParseReader: %v", err)
		}
		if err := parsed.Validate(); err != nil {
			t.Errorf("schema %v: Validate: %+v", schema, err)
		}
	}
}
