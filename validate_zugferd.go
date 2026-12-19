package einvoice

import "github.com/speedata/einvoice/rules"

// validateZUGFeRDGerman checks requirements for Germany that the technical
// annexes of ZUGFeRD 2.3.2 state as notes, but that no schematron checks. They
// are therefore warnings.
//
//   - ZF-DE-1: The delivery date (BT-72) or the invoicing period (BG-14) should
//     be given (§ 14 Abs. 4 Nr. 6 UStG)
//
// The annexes have the note for BT-72 in the profiles Basic WL, Basic, EN 16931
// and Extended. The Minimum profile has no BT-72. XRechnung and PEPPOL have
// their own rules, in which BT-72 is optional. The note asks for the date on
// document level, so line periods (BG-26) do not count.
func (inv *Invoice) validateZUGFeRDGerman() {
	// Invoices without a schema type are written as CII.
	if inv.SchemaType != CII && inv.SchemaType != SchemaTypeUnknown {
		return
	}
	if !inv.IsBasicWL() && !inv.IsBasic() && !inv.IsEN16931() && !inv.IsExtended() {
		return
	}
	if inv.Seller.PostalAddress == nil || inv.Seller.PostalAddress.CountryID != "DE" {
		return
	}
	// There is no supply yet when a prepayment is invoiced.
	if inv.InvoiceTypeCode == DocumentPrepaymentInvoice {
		return
	}
	if inv.OccurrenceDateTime.IsZero() && inv.BillingSpecifiedPeriodStart.IsZero() && inv.BillingSpecifiedPeriodEnd.IsZero() {
		inv.addWarning(rules.ZFDE1, "Invoice of a German seller should have an actual delivery date (BT-72) or an invoicing period (BG-14)")
	}
}
