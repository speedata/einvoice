// Package einvoice reads, writes and validates electronic invoices that
// conform to the European standard EN 16931.
//
// # Formats
//
// Two syntaxes of EN 16931 are supported, for reading and writing:
//
//   - UN/CEFACT Cross Industry Invoice (CII), used by ZUGFeRD, Factur-X
//     and XRechnung
//   - UBL 2.1 Invoice and CreditNote, used by PEPPOL BIS Billing and
//     XRechnung
//
// [ParseXMLFile] and [ParseReader] detect the syntax from the root element
// and record it in [Invoice.SchemaType]. [Invoice.Write] writes the syntax
// given there; set SchemaType to [UBL] to convert a CII invoice and vice
// versa. Invoices built in code with SchemaType [SchemaTypeUnknown] are
// written as CII. A credit note type code (for example
// [DocumentCreditNote]) is written as a UBL CreditNote.
//
// Embedded XML in ZUGFeRD or Factur-X PDF files is not read by this
// package; the einvoice command line tool extracts it.
//
// # Profiles
//
// The specification identifier (BT-24,
// [Invoice.GuidelineSpecifiedDocumentContextParameter]) determines the
// profile, such as [SpecFacturXBasic], [SpecEN16931], [SpecXRechnung30] or
// [SpecPEPPOLBilling30]. There is no separate profile field: methods like
// [Invoice.ProfileLevel], [Invoice.IsBasic] or [Invoice.IsXRechnung] read
// BT-24, the CII writer leaves out fields the profile does not allow, and
// Validate applies the rules of the profile.
//
// # Data model
//
// [Invoice] holds the data of an invoice. The field names follow the CII
// element names; the comments name the EN 16931 business terms (BT-) and
// groups (BG-) they map to, for example
//
//	InvoiceNumber string // BT-1
//
// Amounts are [github.com/shopspring/decimal.Decimal] values, so no
// precision is lost.
//
// # Calculation
//
// When building an invoice, fill in the lines (BG-25) and document level
// allowances and charges (BG-20, BG-21), then call
// [Invoice.UpdateApplicableTradeTax] to compute the VAT breakdown (BG-23)
// and [Invoice.UpdateTotals] to compute the document totals (BG-22), in
// this order.
//
// # Validation
//
// [Invoice.Validate] checks the business rules of EN 16931 (BR-*, BR-CO-*,
// the VAT category rules and others) and, depending on BT-24, the rules of
// PEPPOL BIS Billing 3.0 and XRechnung. For parsed invoices it also checks
// the EN 16931 code lists (BR-CL-*) and syntax binding (CII-SR-*,
// UBL-SR-*, ...) on the XML document. Parsing does not validate; call
// Validate after parsing or building an invoice, and again after changing
// it.
//
// Validate returns a [*ValidationError] that lists the violated rules, or
// nil. Violations of recommendations ("should") are warnings: they do not
// make Validate fail and are available from [Invoice.Warnings]. Rule codes
// are defined in the package [github.com/speedata/einvoice/rules].
//
// Validate also returns nil for a parsed invoice with a missing or unknown
// BT-24, which is not checked at all; see [Invoice.CanValidate].
package einvoice
