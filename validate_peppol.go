package einvoice

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/speedata/einvoice/rules"
)

// validatePEPPOL validates the invoice against PEPPOL BIS Billing 3.0 rules.
//
// PEPPOL (Pan-European Public Procurement On-Line) BIS Billing 3.0 extends
// EN 16931 with additional validation rules required for the PEPPOL network.
//
// This method checks business logic rules that can be validated on the
// Invoice struct. PEPPOL rules that require XML structure validation
// (e.g., PEPPOL-EN16931-R008 for empty elements) are not checked; the
// writers avoid producing empty elements.
//
// The rules follow PEPPOL-EN16931-UBL.sch and PEPPOL-EN16931-CII.sch
// (OpenPEPPOL/peppol-bis-invoice-3). They are applied to the semantic model,
// independent of the syntax, so rules that exist only in the UBL schematron
// (P0104..P0112) also apply to CII invoices.
//
// PEPPOL rules implemented:
//   - PEPPOL-EN16931-R001: Business process must be provided (BT-23)
//   - PEPPOL-EN16931-R002: No more than one note on document level, unless
//     seller and buyer are German
//   - PEPPOL-EN16931-R003: Buyer reference or purchase order reference required (BT-10/BT-13)
//   - PEPPOL-EN16931-R005: VAT accounting currency differs from invoice currency (BT-6/BT-5)
//   - PEPPOL-EN16931-R006: Only one invoiced object on document level (BT-18)
//   - PEPPOL-EN16931-R007: Business process format (BT-23)
//   - PEPPOL-EN16931-R010: Buyer electronic address required (BT-49)
//   - PEPPOL-EN16931-R020: Seller electronic address required (BT-34)
//   - PEPPOL-EN16931-R040: Allowance/charge amount = base amount * percentage / 100
//   - PEPPOL-EN16931-R041: Allowance/charge base amount required with percentage
//   - PEPPOL-EN16931-R042: Allowance/charge percentage required with base amount
//   - PEPPOL-EN16931-R061: Mandate reference required for direct debit (BT-89)
//   - PEPPOL-EN16931-R080: Only one tender or lot reference with type code 50 (BT-17)
//   - PEPPOL-EN16931-R101: Line document reference only for the invoiced object (BT-128)
//   - PEPPOL-EN16931-R110: Start date of line period within invoice period (BT-134)
//   - PEPPOL-EN16931-R111: End date of line period within invoice period (BT-135)
//   - PEPPOL-EN16931-R120: Invoice line net amount calculation validation
//   - PEPPOL-EN16931-R121: Base quantity must be positive above zero
//   - PEPPOL-EN16931-R130: Unit code of price base quantity must match invoiced quantity
//   - PEPPOL-EN16931-P0100: Invoice type code allowed in the profile (BT-3)
//   - PEPPOL-EN16931-P0104..P0111: VAT category matches the exemption reason code (BT-118/BT-121)
//   - PEPPOL-EN16931-P0112: Invoice type codes 326, 384 and 389 only for domestic
//     German (or, for 384, Slovak) invoices (BT-3)
//
// Not checked:
//   - PEPPOL-EN16931-R100 (one invoiced object per line): the model holds a
//     single line document reference; the CII schema allows only one
//   - PEPPOL-EN16931-P0101: the model does not record whether a UBL document
//     was a CreditNote; P0100 covers the credit note type codes instead, as
//     in the CII schematron
//   - Rules on the XML structure (R008, R044, R046, R051, R053..R055)
//   - Country-specific rules (DE-R-*, DK-R-*, GR-*, IS-R-*, IT-R-*, NL-R-*,
//     NO-R-*, SE-R-*)
//   - Code list validations (PEPPOL-EN16931-CL*)
//   - Common identifier format rules (PEPPOL-COMMON-R*)
func (inv *Invoice) validatePEPPOL() {
	// PEPPOL-EN16931-R001: Business process MUST be provided (BT-23)
	if inv.BPSpecifiedDocumentContextParameter == "" {
		inv.addViolation(rules.PEPPOLEN16931R1, "Business process MUST be provided")
	}

	// PEPPOL-EN16931-R007: Business process format validation
	if inv.BPSpecifiedDocumentContextParameter != "" {
		if err := ValidateBusinessProcessID(inv.BPSpecifiedDocumentContextParameter); err != nil {
			inv.addViolation(rules.PEPPOLEN16931R7, err.Error())
		}
	}

	// PEPPOL-EN16931-R002: No more than one note is allowed on document level,
	// unless both the buyer and seller are German organizations
	if len(inv.Notes) > 1 && !inv.peppolSellerAndBuyerInGermany() {
		inv.addViolation(rules.PEPPOLEN16931R2, "No more than one note is allowed on document level")
	}

	// PEPPOL-EN16931-R003: A buyer reference or purchase order reference MUST be provided
	// BT-10 (BuyerReference) or BT-13 (BuyerOrderReferencedDocument)
	if inv.BuyerReference == "" && inv.BuyerOrderReferencedDocument == "" {
		inv.addViolation(rules.PEPPOLEN16931R3, "A buyer reference or purchase order reference MUST be provided")
	}

	// PEPPOL-EN16931-R010: Buyer electronic address MUST be provided (BT-49)
	if inv.Buyer.URIUniversalCommunication == "" {
		inv.addViolation(rules.PEPPOLEN16931R10, "Buyer electronic address MUST be provided")
	}

	// PEPPOL-EN16931-R020: Seller electronic address MUST be provided (BT-34)
	if inv.Seller.URIUniversalCommunication == "" {
		inv.addViolation(rules.PEPPOLEN16931R20, "Seller electronic address MUST be provided")
	}

	// PEPPOL-EN16931-R005: VAT accounting currency code (BT-6) MUST be
	// different from invoice currency code (BT-5) when provided
	if inv.TaxCurrencyCode != "" && inv.TaxCurrencyCode == inv.InvoiceCurrencyCode {
		inv.addViolation(rules.PEPPOLEN16931R5, fmt.Sprintf("VAT accounting currency code (BT-6) %s MUST be different from invoice currency code (BT-5)", inv.TaxCurrencyCode))
	}

	// PEPPOL-EN16931-R006: Only one invoiced object (BT-18, type code 130)
	// PEPPOL-EN16931-R080: Only one document reference with type code 50 (BT-17)
	var invoicedObjects, typeCode50 int
	for _, doc := range inv.AdditionalReferencedDocument {
		switch doc.TypeCode {
		case "130":
			invoicedObjects++
		case "50":
			typeCode50++
		}
	}
	if invoicedObjects > 1 {
		inv.addViolation(rules.PEPPOLEN16931R6, fmt.Sprintf("Only one invoiced object is allowed on document level, found %d", invoicedObjects))
	}
	if typeCode50 > 1 {
		inv.addViolation(rules.PEPPOLEN16931R80, fmt.Sprintf("Only one document reference with type code 50 is allowed on document level, found %d", typeCode50))
	}

	// PEPPOL-EN16931-R061: Mandate reference (BT-89) MUST be provided for
	// direct debit (payment means 49 and 59)
	for _, pm := range inv.PaymentMeans {
		if (pm.TypeCode == 49 || pm.TypeCode == 59) && !inv.hasDirectDebitMandateID() {
			inv.addViolation(rules.PEPPOLEN16931R61, fmt.Sprintf("Mandate reference (BT-89) MUST be provided for direct debit (payment means code %d)", pm.TypeCode))
			break
		}
	}

	inv.validatePEPPOLAllowanceCharges()
	inv.validatePEPPOLLineReferences()
	inv.validatePEPPOLProfile()

	// Validate invoice line calculations (R120, R121, R130)
	inv.validatePEPPOLLineCalculations()
}

// hasDirectDebitMandateID reports whether any payment terms carry a mandate
// reference (BT-89).
func (inv *Invoice) hasDirectDebitMandateID() bool {
	for _, pt := range inv.SpecifiedTradePaymentTerms {
		if pt.DirectDebitMandateID != "" {
			return true
		}
	}
	return false
}

// peppolSellerAndBuyerInGermany reports whether seller and buyer postal
// addresses are in Germany ($supplierCountryIsDE and $customerCountryIsDE in
// PEPPOL-EN16931-UBL.sch).
func (inv *Invoice) peppolSellerAndBuyerInGermany() bool {
	return partyPostalCountry(&inv.Seller) == "DE" && partyPostalCountry(&inv.Buyer) == "DE"
}

// partyPostalCountry returns the upper-cased country code of the party's
// postal address, or "" if there is none.
func partyPostalCountry(p *Party) string {
	if p == nil || p.PostalAddress == nil {
		return ""
	}
	return strings.ToUpper(strings.TrimSpace(p.PostalAddress.CountryID))
}

// partyVATCountry returns the upper-cased first two characters of the
// party's VAT identifier, or "" if there is none.
func partyVATCountry(p *Party) string {
	if p == nil {
		return ""
	}
	vat := strings.TrimSpace(p.VATaxRegistration)
	if len(vat) < 2 {
		return ""
	}
	return strings.ToUpper(vat[:2])
}

// peppolSupplierCountry returns the supplier country as defined by
// $supplierCountry in PEPPOL-EN16931-UBL.sch: the prefix of the seller VAT
// identifier, else the prefix of the tax representative VAT identifier, else
// the seller postal address country, else "XX".
func (inv *Invoice) peppolSupplierCountry() string {
	if c := partyVATCountry(&inv.Seller); c != "" {
		return c
	}
	if c := partyVATCountry(inv.SellerTaxRepresentativeTradeParty); c != "" {
		return c
	}
	if c := partyPostalCountry(&inv.Seller); c != "" {
		return c
	}
	return "XX"
}

// peppolCustomerCountry returns the customer country as defined by
// $customerCountry in PEPPOL-EN16931-UBL.sch: the prefix of the buyer VAT
// identifier, else the buyer postal address country, else "XX".
func (inv *Invoice) peppolCustomerCountry() string {
	if c := partyVATCountry(&inv.Buyer); c != "" {
		return c
	}
	if c := partyPostalCountry(&inv.Buyer); c != "" {
		return c
	}
	return "XX"
}

// validatePEPPOLAllowanceCharges checks document and line level allowances
// and charges (BG-20, BG-21, BG-27, BG-28) against PEPPOL-EN16931-R040..R042.
// Price level allowances (BT-147) are not covered by these rules.
func (inv *Invoice) validatePEPPOLAllowanceCharges() {
	check := func(ac *AllowanceCharge, where string) {
		kind := "allowance"
		if ac.ChargeIndicator {
			kind = "charge"
		}
		hasPercent := ac.calculationPercentSet()
		hasBasis := ac.basisAmountSet()

		// PEPPOL-EN16931-R041: Base amount MUST be provided when percentage is provided
		if hasPercent && !hasBasis {
			inv.addViolation(rules.PEPPOLEN16931R41, fmt.Sprintf("%s %s: base amount MUST be provided when percentage is provided", where, kind))
		}
		// PEPPOL-EN16931-R042: Percentage MUST be provided when base amount is provided
		if hasBasis && !hasPercent {
			inv.addViolation(rules.PEPPOLEN16931R42, fmt.Sprintf("%s %s: percentage MUST be provided when base amount is provided", where, kind))
		}
		// PEPPOL-EN16931-R040: Amount MUST equal base amount * percentage / 100
		// (tolerance 0.02, u:slack in the schematron)
		if hasPercent && hasBasis {
			expected := ac.BasisAmount.Mul(ac.CalculationPercent).Div(decimal.NewFromInt(100))
			if ac.ActualAmount.Sub(expected).Abs().GreaterThan(decimal.RequireFromString("0.02")) {
				inv.addViolation(rules.PEPPOLEN16931R40, fmt.Sprintf("%s %s: amount %s MUST equal base amount %s * percentage %s / 100 = %s",
					where, kind, ac.ActualAmount.String(), ac.BasisAmount.String(), ac.CalculationPercent.String(), expected.String()))
			}
		}
	}

	for i := range inv.SpecifiedTradeAllowanceCharge {
		check(&inv.SpecifiedTradeAllowanceCharge[i], "Document level")
	}
	for i := range inv.InvoiceLines {
		line := &inv.InvoiceLines[i]
		where := fmt.Sprintf("Invoice line %s", line.LineID)
		for j := range line.InvoiceLineAllowances {
			check(&line.InvoiceLineAllowances[j], where)
		}
		for j := range line.InvoiceLineCharges {
			check(&line.InvoiceLineCharges[j], where)
		}
	}
}

// validatePEPPOLLineReferences checks the line object reference (BT-128,
// PEPPOL-EN16931-R101) and the line period (BG-26, PEPPOL-EN16931-R110 and
// R111).
func (inv *Invoice) validatePEPPOLLineReferences() {
	for i := range inv.InvoiceLines {
		line := &inv.InvoiceLines[i]

		// PEPPOL-EN16931-R101: Element Document reference can only be used for
		// Invoice line object (type code 130)
		if (line.AdditionalReferencedDocumentID != "" || line.AdditionalReferencedDocumentTypeCode != "") &&
			line.AdditionalReferencedDocumentTypeCode != "130" {
			inv.addViolation(rules.PEPPOLEN16931R101, fmt.Sprintf("Invoice line %s: document reference can only be used for the invoice line object (type code 130), got type code %q", line.LineID, line.AdditionalReferencedDocumentTypeCode))
		}

		// PEPPOL-EN16931-R110: Start date of line period MUST be within invoice period
		if !inv.BillingSpecifiedPeriodStart.IsZero() && !line.BillingSpecifiedPeriodStart.IsZero() &&
			line.BillingSpecifiedPeriodStart.Before(inv.BillingSpecifiedPeriodStart) {
			inv.addViolation(rules.PEPPOLEN16931R110, fmt.Sprintf("Invoice line %s: start date %s of line period MUST NOT be before invoice period start date %s",
				line.LineID, line.BillingSpecifiedPeriodStart.Format("2006-01-02"), inv.BillingSpecifiedPeriodStart.Format("2006-01-02")))
		}

		// PEPPOL-EN16931-R111: End date of line period MUST be within invoice period
		if !inv.BillingSpecifiedPeriodEnd.IsZero() && !line.BillingSpecifiedPeriodEnd.IsZero() &&
			line.BillingSpecifiedPeriodEnd.After(inv.BillingSpecifiedPeriodEnd) {
			inv.addViolation(rules.PEPPOLEN16931R111, fmt.Sprintf("Invoice line %s: end date %s of line period MUST NOT be after invoice period end date %s",
				line.LineID, line.BillingSpecifiedPeriodEnd.Format("2006-01-02"), inv.BillingSpecifiedPeriodEnd.Format("2006-01-02")))
		}
	}
}

// peppolProfileProcesses are the business processes (BT-23) for which
// $profile in PEPPOL-EN16931-UBL.sch is '01' or '02'.
var peppolProfileProcesses = map[BusinessProcessID]bool{
	BPPEPPOLBilling01:                         true,
	"urn:peppol:france:billing:regulated":     true,
	"urn:peppol:france:billing:non-regulated": true,
	"urn:peppol:bis:billing_with_response":    true,
}

// peppolInvoiceTypeCodes are the invoice type codes (BT-3) allowed by
// PEPPOL-EN16931-P0100 in PEPPOL-EN16931-CII.sch. The list includes the
// credit note type codes, which the UBL schematron checks separately for
// CreditNote documents (P0101).
var peppolInvoiceTypeCodes = map[int]bool{
	71: true, 80: true, 81: true, 82: true, 83: true, 84: true, 102: true,
	218: true, 219: true, 326: true, 331: true, 380: true, 381: true,
	382: true, 383: true, 384: true, 386: true, 388: true, 393: true,
	395: true, 396: true, 532: true, 553: true, 575: true, 623: true,
	780: true, 817: true, 870: true, 875: true, 876: true, 877: true,
}

// peppolExemptionCategories maps a VAT exemption reason code (BT-121) to the
// VAT category code (BT-118) it requires (PEPPOL-EN16931-P0104..P0111).
var peppolExemptionCategories = []struct {
	reasonCode string
	category   string
	rule       rules.Rule
}{
	{"VATEX-EU-G", "G", rules.PEPPOLEN16931P104},
	{"VATEX-EU-O", "O", rules.PEPPOLEN16931P105},
	{"VATEX-EU-IC", "K", rules.PEPPOLEN16931P106},
	{"VATEX-EU-AE", "AE", rules.PEPPOLEN16931P107},
	{"VATEX-EU-D", "E", rules.PEPPOLEN16931P108},
	{"VATEX-EU-F", "E", rules.PEPPOLEN16931P109},
	{"VATEX-EU-I", "E", rules.PEPPOLEN16931P110},
	{"VATEX-EU-J", "E", rules.PEPPOLEN16931P111},
}

// validatePEPPOLProfile checks the PEPPOL profile rules on the invoice type
// code (BT-3) and the VAT breakdown (BG-23).
func (inv *Invoice) validatePEPPOLProfile() {
	// PEPPOL-EN16931-P0100: Invoice type code MUST be set according to the profile
	if peppolProfileProcesses[inv.BPSpecifiedDocumentContextParameter] && !peppolInvoiceTypeCodes[int(inv.InvoiceTypeCode)] {
		inv.addViolation(rules.PEPPOLEN16931P100, fmt.Sprintf("Invoice type code %d is not allowed in the PEPPOL billing profile", inv.InvoiceTypeCode))
	}

	// PEPPOL-EN16931-P0112: Invoice type codes 326 and 389 only for German
	// seller and buyer, 384 also for Slovak seller and buyer
	switch inv.InvoiceTypeCode {
	case DocumentPartialInvoice, DocumentCorrectedInvoice, DocumentSelfBilledInvoice:
		allowed := inv.peppolSellerAndBuyerInGermany() ||
			(inv.InvoiceTypeCode == DocumentCorrectedInvoice && inv.peppolSupplierCountry() == "SK" && inv.peppolCustomerCountry() == "SK")
		if !allowed {
			inv.addViolation(rules.PEPPOLEN16931P112, fmt.Sprintf("Invoice type code %d is only allowed when both buyer and seller are German organizations (384 also for Slovak organizations)", inv.InvoiceTypeCode))
		}
	}

	// PEPPOL-EN16931-P0104..P0111: VAT category code MUST match the exemption
	// reason code
	for i := range inv.TradeTaxes {
		tt := &inv.TradeTaxes[i]
		reason := strings.ToUpper(tt.ExemptionReasonCode)
		for _, ec := range peppolExemptionCategories {
			if reason == ec.reasonCode && strings.TrimSpace(tt.CategoryCode) != ec.category {
				inv.addViolation(ec.rule, fmt.Sprintf("VAT breakdown with exemption reason code %s MUST use VAT category %s, got %q", tt.ExemptionReasonCode, ec.category, tt.CategoryCode))
			}
		}
	}
}

// validatePEPPOLLineCalculations validates line-level calculation rules using PEPPOL rule codes.
func (inv *Invoice) validatePEPPOLLineCalculations() {
	inv.validateLineCalculations(
		rules.PEPPOLEN16931R120,
		rules.PEPPOLEN16931R121,
		rules.PEPPOLEN16931R130,
		inv.addViolation,
	)
}

// validateUserLineCalculations applies the same line calculation checks for non-PEPPOL invoices
// but reports violations under the custom rule BR-USER-05.
func (inv *Invoice) validateUserLineCalculations() {
	inv.validateLineCalculations(
		rules.BRUSER05,
		rules.BRUSER05,
		rules.BRUSER05,
		inv.addWarning,
	)
}

// validateLineCalculations validates line-level calculation rules.
//
// These checks ensure that line-level calculations are mathematically correct,
// catching errors before they cascade to document-level totals.
// The provided rule codes control how violations are reported for:
//   - calcRule: invoice line net amount calculation
//   - baseQtyRule: base quantity positivity
//   - unitRule: unit of measure alignment
func (inv *Invoice) validateLineCalculations(
	calcRule rules.Rule,
	baseQtyRule rules.Rule,
	unitRule rules.Rule,
	report func(rule rules.Rule, text string),
) {
	for i := range inv.InvoiceLines {
		// Create line reference for error messages
		lineRef := inv.InvoiceLines[i].LineID
		if lineRef == "" {
			lineRef = strconv.Itoa(i + 1)
		}

		// PEPPOL-EN16931-R121: Base quantity MUST be a positive number above zero
		// Only validate if BasisQuantity was explicitly set (non-zero in parsed XML)
		// When element is missing, parser returns zero and we default to 1 for calculation
		if !inv.InvoiceLines[i].BasisQuantity.IsZero() && !inv.InvoiceLines[i].BasisQuantity.GreaterThan(decimal.Zero) {
			report(baseQtyRule,
				fmt.Sprintf("Line %s: Base quantity MUST be a positive number above zero (got %s)",
					lineRef, inv.InvoiceLines[i].BasisQuantity))
		}

		// PEPPOL-EN16931-R130: Unit code of price base quantity MUST be same as invoiced quantity
		// Only validate if BasisQuantityUnit is specified (element present in XML)
		if inv.InvoiceLines[i].BasisQuantityUnit != "" && inv.InvoiceLines[i].BasisQuantityUnit != inv.InvoiceLines[i].BilledQuantityUnit {
			report(unitRule,
				fmt.Sprintf("Line %s: Unit code of price base quantity (%s) MUST be same as invoiced quantity (%s)",
					lineRef, inv.InvoiceLines[i].BasisQuantityUnit, inv.InvoiceLines[i].BilledQuantityUnit))
		}

		// PEPPOL-EN16931-R120: Invoice line net amount calculation
		// Formula: (quantity × price / baseQty) + charges - allowances
		baseQty := inv.InvoiceLines[i].BasisQuantity
		if baseQty.IsZero() {
			// Default to 1 when not specified (per EN 16931)
			baseQty = decimal.NewFromInt(1)
		}

		// Calculate: BilledQuantity × NetPrice / BasisQuantity
		calculated := inv.InvoiceLines[i].BilledQuantity.Mul(inv.InvoiceLines[i].NetPrice).Div(baseQty)

		// Add line-level charges (BG-28)
		chargeTotal := decimal.Zero
		for j := range inv.InvoiceLines[i].InvoiceLineCharges {
			calculated = calculated.Add(inv.InvoiceLines[i].InvoiceLineCharges[j].ActualAmount)
			chargeTotal = chargeTotal.Add(inv.InvoiceLines[i].InvoiceLineCharges[j].ActualAmount)
		}

		// Subtract line-level allowances (BG-27)
		allowanceTotal := decimal.Zero
		for j := range inv.InvoiceLines[i].InvoiceLineAllowances {
			calculated = calculated.Sub(inv.InvoiceLines[i].InvoiceLineAllowances[j].ActualAmount)
			allowanceTotal = allowanceTotal.Add(inv.InvoiceLines[i].InvoiceLineAllowances[j].ActualAmount)
		}

		// Round to 2 decimal places (per PEPPOL schematron)
		expected := roundHalfUp(calculated, 2)

		if !inv.InvoiceLines[i].Total.Equal(expected) {
			report(calcRule,
				fmt.Sprintf("Line %s: Invoice line net amount %s does not match calculated %s "+
					"(qty %s × price %s / baseQty %s + charges %s - allowances %s)",
					lineRef, inv.InvoiceLines[i].Total, expected,
					inv.InvoiceLines[i].BilledQuantity, inv.InvoiceLines[i].NetPrice, baseQty,
					chargeTotal, allowanceTotal))
		}
	}
}
