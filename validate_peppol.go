package einvoice

import (
	"fmt"
	"strconv"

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
// Common PEPPOL rules implemented:
//   - PEPPOL-EN16931-R001: Business process must be provided (BT-23)
//   - PEPPOL-EN16931-R002: No more than one note on document level
//   - PEPPOL-EN16931-R003: Buyer reference or purchase order reference required (BT-10/BT-13)
//   - PEPPOL-EN16931-R010: Buyer electronic address required (BT-49)
//   - PEPPOL-EN16931-R020: Seller electronic address required (BT-34)
//   - PEPPOL-EN16931-R120: Invoice line net amount calculation validation
//   - PEPPOL-EN16931-R121: Base quantity must be positive above zero
//   - PEPPOL-EN16931-R130: Unit code of price base quantity must match invoiced quantity
//
// Note: Full PEPPOL validation also requires checking the XML structure and
// additional business rules. This is a basic implementation covering the most
// common PEPPOL requirements. Country-specific rules (DK, IT, NL, NO, SE) and
// advanced validations are not yet implemented.
//
// TODO: Implement additional PEPPOL rules:
//   - PEPPOL-EN16931-R005: VAT accounting currency code validation
//   - PEPPOL-EN16931-R006: Only one invoiced object on document level
//   - PEPPOL-EN16931-R110: Start date of line period within invoice period
//   - PEPPOL-EN16931-R111: End date of line period within invoice period
//   - Country-specific rules (DK-R-*, IT-R-*, NL-R-*, NO-R-*, SE-R-*)
//   - Code list validations (PEPPOL-EN16931-CL*)
//   - Format validations (PEPPOL-EN16931-F*)
//   - Profile-specific rules (PEPPOL-EN16931-P*)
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

	// PEPPOL-EN16931-R002: No more than one note is allowed on document level
	if len(inv.Notes) > 1 {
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

	// Validate invoice line calculations (R120, R121, R130)
	inv.validatePEPPOLLineCalculations()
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
