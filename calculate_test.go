package einvoice

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// TestUpdateTotals_BasicCalculation tests the basic calculation of totals from invoice lines
// according to BR-CO-10: LineTotal should be the sum of all invoice line net amounts
func TestUpdateTotals_BasicCalculation(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{Total: decimal.NewFromFloat(100.00)},
			{Total: decimal.NewFromFloat(200.00)},
			{Total: decimal.NewFromFloat(50.50)},
		},
		TradeTaxes: []TradeTax{
			{CalculatedAmount: decimal.NewFromFloat(19.00)},
			{CalculatedAmount: decimal.NewFromFloat(38.00)},
		},
	}

	inv.UpdateTotals()

	// BR-CO-10: LineTotal = Sum of invoice line totals
	expectedLineTotal := decimal.NewFromFloat(350.50)
	if !inv.LineTotal.Equal(expectedLineTotal) {
		t.Errorf("LineTotal = %s, want %s (BR-CO-10)", inv.LineTotal, expectedLineTotal)
	}

	// TaxTotal = Sum of calculated tax amounts
	expectedTaxTotal := decimal.NewFromFloat(57.00)
	if !inv.TaxTotal.Equal(expectedTaxTotal) {
		t.Errorf("TaxTotal = %s, want %s", inv.TaxTotal, expectedTaxTotal)
	}

	// BR-CO-13: TaxBasisTotal = LineTotal (no allowances/charges)
	if !inv.TaxBasisTotal.Equal(expectedLineTotal) {
		t.Errorf("TaxBasisTotal = %s, want %s (BR-CO-13)", inv.TaxBasisTotal, expectedLineTotal)
	}

	// BR-CO-15: GrandTotal = TaxBasisTotal + TaxTotal
	expectedGrandTotal := decimal.NewFromFloat(407.50)
	if !inv.GrandTotal.Equal(expectedGrandTotal) {
		t.Errorf("GrandTotal = %s, want %s (BR-CO-15)", inv.GrandTotal, expectedGrandTotal)
	}

	// BR-CO-16: DuePayableAmount = GrandTotal (no prepaid/rounding)
	if !inv.DuePayableAmount.Equal(expectedGrandTotal) {
		t.Errorf("DuePayableAmount = %s, want %s (BR-CO-16)", inv.DuePayableAmount, expectedGrandTotal)
	}
}

// TestUpdateTotals_WithAllowancesAndCharges tests that document-level allowances
// and charges are correctly applied according to BR-CO-13
func TestUpdateTotals_WithAllowancesAndCharges(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{Total: decimal.NewFromFloat(1000.00)},
		},
		TradeTaxes: []TradeTax{
			{CalculatedAmount: decimal.NewFromFloat(171.00)}, // 19% of 900
		},
		// Provide actual allowances/charges instead of manually setting totals
		// UpdateTotals() will calculate AllowanceTotal and ChargeTotal from these
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator: false,
				ActualAmount:    decimal.NewFromFloat(100.00),
			},
			{
				ChargeIndicator: false,
				ActualAmount:    decimal.NewFromFloat(50.00),
			},
			{
				ChargeIndicator: true,
				ActualAmount:    decimal.NewFromFloat(50.00),
			},
		},
	}

	inv.UpdateTotals()

	// BR-CO-10: LineTotal = Sum of invoice lines
	expectedLineTotal := decimal.NewFromFloat(1000.00)
	if !inv.LineTotal.Equal(expectedLineTotal) {
		t.Errorf("LineTotal = %s, want %s (BR-CO-10)", inv.LineTotal, expectedLineTotal)
	}

	// BR-CO-13: TaxBasisTotal = LineTotal - AllowanceTotal + ChargeTotal
	// = 1000 - 150 + 50 = 900
	expectedTaxBasisTotal := decimal.NewFromFloat(900.00)
	if !inv.TaxBasisTotal.Equal(expectedTaxBasisTotal) {
		t.Errorf("TaxBasisTotal = %s, want %s (BR-CO-13: LineTotal - AllowanceTotal + ChargeTotal)",
			inv.TaxBasisTotal, expectedTaxBasisTotal)
	}

	// BR-CO-15: GrandTotal = TaxBasisTotal + TaxTotal
	// = 900 + 171 = 1071
	expectedGrandTotal := decimal.NewFromFloat(1071.00)
	if !inv.GrandTotal.Equal(expectedGrandTotal) {
		t.Errorf("GrandTotal = %s, want %s (BR-CO-15)", inv.GrandTotal, expectedGrandTotal)
	}
}

// TestUpdateTotals_WithRoundingAmount tests that rounding amount is correctly
// applied according to BR-CO-16
func TestUpdateTotals_WithRoundingAmount(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{Total: decimal.NewFromFloat(100.00)},
		},
		TradeTaxes: []TradeTax{
			{CalculatedAmount: decimal.NewFromFloat(19.00)},
		},
		TotalPrepaid:   decimal.NewFromFloat(50.00), // BT-113
		RoundingAmount: decimal.NewFromFloat(-0.14), // BT-114
	}

	inv.UpdateTotals()

	// BR-CO-16: DuePayableAmount = GrandTotal - TotalPrepaid + RoundingAmount
	// = 119.00 - 50.00 + (-0.14) = 68.86
	expectedDuePayableAmount := decimal.NewFromFloat(68.86)
	if !inv.DuePayableAmount.Equal(expectedDuePayableAmount) {
		t.Errorf("DuePayableAmount = %s, want %s (BR-CO-16: GrandTotal - TotalPrepaid + RoundingAmount)",
			inv.DuePayableAmount, expectedDuePayableAmount)
	}
}

// TestUpdateTotals_Idempotent tests that calling UpdateTotals() multiple times
// produces the same result (fixes the accumulation bug)
func TestUpdateTotals_Idempotent(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{Total: decimal.NewFromFloat(100.00)},
			{Total: decimal.NewFromFloat(200.00)},
		},
		TradeTaxes: []TradeTax{
			{CalculatedAmount: decimal.NewFromFloat(57.00)},
		},
	}

	// Call UpdateTotals() first time
	inv.UpdateTotals()
	firstLineTotal := inv.LineTotal
	firstTaxTotal := inv.TaxTotal
	firstGrandTotal := inv.GrandTotal

	// Call UpdateTotals() second time
	inv.UpdateTotals()

	// Results should be identical
	if !inv.LineTotal.Equal(firstLineTotal) {
		t.Errorf("Second call: LineTotal = %s, want %s (should be idempotent)",
			inv.LineTotal, firstLineTotal)
	}

	if !inv.TaxTotal.Equal(firstTaxTotal) {
		t.Errorf("Second call: TaxTotal = %s, want %s (should be idempotent)",
			inv.TaxTotal, firstTaxTotal)
	}

	if !inv.GrandTotal.Equal(firstGrandTotal) {
		t.Errorf("Second call: GrandTotal = %s, want %s (should be idempotent)",
			inv.GrandTotal, firstGrandTotal)
	}

	// Call UpdateTotals() third time to be sure
	inv.UpdateTotals()

	if !inv.LineTotal.Equal(firstLineTotal) {
		t.Errorf("Third call: LineTotal = %s, want %s (should be idempotent)",
			inv.LineTotal, firstLineTotal)
	}
}

// TestUpdateTotals_ComprehensiveScenario tests all business rules together
// with a realistic invoice scenario
func TestUpdateTotals_ComprehensiveScenario(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{Total: decimal.NewFromFloat(500.00)}, // Line 1
			{Total: decimal.NewFromFloat(300.00)}, // Line 2
			{Total: decimal.NewFromFloat(200.00)}, // Line 3
		},
		TradeTaxes: []TradeTax{
			{CalculatedAmount: decimal.NewFromFloat(152.00)}, // 19% VAT on 800 basis
		},
		// Provide actual allowances/charges instead of manually setting totals
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator: false,
				ActualAmount:    decimal.NewFromFloat(150.00), // Document discount
			},
			{
				ChargeIndicator: false,
				ActualAmount:    decimal.NewFromFloat(100.00), // Additional discount
			},
			{
				ChargeIndicator: true,
				ActualAmount:    decimal.NewFromFloat(50.00), // Shipping charge
			},
		},
		TotalPrepaid:   decimal.NewFromFloat(100.00), // Partial payment
		RoundingAmount: decimal.NewFromFloat(0.05),   // Rounding
	}

	inv.UpdateTotals()

	// BR-CO-10: LineTotal = 500 + 300 + 200 = 1000
	expectedLineTotal := decimal.NewFromFloat(1000.00)
	if !inv.LineTotal.Equal(expectedLineTotal) {
		t.Errorf("LineTotal = %s, want %s (BR-CO-10)", inv.LineTotal, expectedLineTotal)
	}

	// TaxTotal = 152 (from TradeTaxes)
	expectedTaxTotal := decimal.NewFromFloat(152.00)
	if !inv.TaxTotal.Equal(expectedTaxTotal) {
		t.Errorf("TaxTotal = %s, want %s", inv.TaxTotal, expectedTaxTotal)
	}

	// BR-CO-13: TaxBasisTotal = 1000 - 250 + 50 = 800
	expectedTaxBasisTotal := decimal.NewFromFloat(800.00)
	if !inv.TaxBasisTotal.Equal(expectedTaxBasisTotal) {
		t.Errorf("TaxBasisTotal = %s, want %s (BR-CO-13)", inv.TaxBasisTotal, expectedTaxBasisTotal)
	}

	// BR-CO-15: GrandTotal = 800 + 152 = 952
	expectedGrandTotal := decimal.NewFromFloat(952.00)
	if !inv.GrandTotal.Equal(expectedGrandTotal) {
		t.Errorf("GrandTotal = %s, want %s (BR-CO-15)", inv.GrandTotal, expectedGrandTotal)
	}

	// BR-CO-16: DuePayableAmount = 952 - 100 + 0.05 = 852.05
	expectedDuePayableAmount := decimal.NewFromFloat(852.05)
	if !inv.DuePayableAmount.Equal(expectedDuePayableAmount) {
		t.Errorf("DuePayableAmount = %s, want %s (BR-CO-16)", inv.DuePayableAmount, expectedDuePayableAmount)
	}
}

// TestUpdateTotals_ZeroValues tests that UpdateTotals works correctly with zero values
func TestUpdateTotals_ZeroValues(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{},
		TradeTaxes:   []TradeTax{},
	}

	inv.UpdateTotals()

	if !inv.LineTotal.IsZero() {
		t.Errorf("LineTotal = %s, want 0", inv.LineTotal)
	}

	if !inv.TaxTotal.IsZero() {
		t.Errorf("TaxTotal = %s, want 0", inv.TaxTotal)
	}

	if !inv.TaxBasisTotal.IsZero() {
		t.Errorf("TaxBasisTotal = %s, want 0", inv.TaxBasisTotal)
	}

	if !inv.GrandTotal.IsZero() {
		t.Errorf("GrandTotal = %s, want 0", inv.GrandTotal)
	}

	if !inv.DuePayableAmount.IsZero() {
		t.Errorf("DuePayableAmount = %s, want 0", inv.DuePayableAmount)
	}
}

// TestUpdateApplicableTradeTax_WithDocumentLevelAllowances tests that document-level
// allowances are correctly subtracted from the tax basis amount (Bug #4 fix)
func TestUpdateApplicableTradeTax_WithDocumentLevelAllowances(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromFloat(19),
				Total:                    decimal.NewFromFloat(1000.00),
			},
		},
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator:                       false, // Allowance
				ActualAmount:                          decimal.NewFromFloat(100.00),
				CategoryTradeTaxCategoryCode:          "S",
				CategoryTradeTaxRateApplicablePercent: decimal.NewFromFloat(19),
			},
		},
	}

	inv.UpdateApplicableTradeTax(map[string]string{})

	// Should have one tax entry for category S with 19%
	if len(inv.TradeTaxes) != 1 {
		t.Fatalf("Expected 1 TradeTax entry, got %d", len(inv.TradeTaxes))
	}

	tt := inv.TradeTaxes[0]

	// BR-S-8: Basis amount should be line total minus allowance
	// = 1000 - 100 = 900
	expectedBasisAmount := decimal.NewFromFloat(900.00)
	if !tt.BasisAmount.Equal(expectedBasisAmount) {
		t.Errorf("BasisAmount = %s, want %s (should subtract allowance)", tt.BasisAmount, expectedBasisAmount)
	}

	// Tax should be 19% of 900 = 171
	expectedTax := decimal.NewFromFloat(171.00)
	if !tt.CalculatedAmount.Equal(expectedTax) {
		t.Errorf("CalculatedAmount = %s, want %s", tt.CalculatedAmount, expectedTax)
	}

	if tt.CategoryCode != "S" {
		t.Errorf("CategoryCode = %s, want S", tt.CategoryCode)
	}
}

// TestUpdateApplicableTradeTax_WithDocumentLevelCharges tests that document-level
// charges are correctly added to the tax basis amount (Bug #4 fix)
func TestUpdateApplicableTradeTax_WithDocumentLevelCharges(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromFloat(19),
				Total:                    decimal.NewFromFloat(1000.00),
			},
		},
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator:                       true, // Charge
				ActualAmount:                          decimal.NewFromFloat(50.00),
				CategoryTradeTaxCategoryCode:          "S",
				CategoryTradeTaxRateApplicablePercent: decimal.NewFromFloat(19),
			},
		},
	}

	inv.UpdateApplicableTradeTax(map[string]string{})

	// Should have one tax entry for category S with 19%
	if len(inv.TradeTaxes) != 1 {
		t.Fatalf("Expected 1 TradeTax entry, got %d", len(inv.TradeTaxes))
	}

	tt := inv.TradeTaxes[0]

	// BR-S-8: Basis amount should be line total plus charge
	// = 1000 + 50 = 1050
	expectedBasisAmount := decimal.NewFromFloat(1050.00)
	if !tt.BasisAmount.Equal(expectedBasisAmount) {
		t.Errorf("BasisAmount = %s, want %s (should add charge)", tt.BasisAmount, expectedBasisAmount)
	}

	// Tax should be 19% of 1050 = 199.50
	expectedTax := decimal.NewFromFloat(199.50)
	if !tt.CalculatedAmount.Equal(expectedTax) {
		t.Errorf("CalculatedAmount = %s, want %s", tt.CalculatedAmount, expectedTax)
	}
}

// TestUpdateApplicableTradeTax_MixedAllowancesAndCharges tests a realistic scenario
// with both allowances and charges on the same tax category
func TestUpdateApplicableTradeTax_MixedAllowancesAndCharges(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromFloat(19),
				Total:                    decimal.NewFromFloat(1000.00),
			},
			{
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromFloat(19),
				Total:                    decimal.NewFromFloat(500.00),
			},
		},
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator:                       false, // Allowance
				ActualAmount:                          decimal.NewFromFloat(150.00),
				CategoryTradeTaxCategoryCode:          "S",
				CategoryTradeTaxRateApplicablePercent: decimal.NewFromFloat(19),
			},
			{
				ChargeIndicator:                       true, // Charge (shipping)
				ActualAmount:                          decimal.NewFromFloat(50.00),
				CategoryTradeTaxCategoryCode:          "S",
				CategoryTradeTaxRateApplicablePercent: decimal.NewFromFloat(19),
			},
		},
	}

	inv.UpdateApplicableTradeTax(map[string]string{})

	if len(inv.TradeTaxes) != 1 {
		t.Fatalf("Expected 1 TradeTax entry, got %d", len(inv.TradeTaxes))
	}

	tt := inv.TradeTaxes[0]

	// Basis = (1000 + 500) - 150 + 50 = 1400
	expectedBasisAmount := decimal.NewFromFloat(1400.00)
	if !tt.BasisAmount.Equal(expectedBasisAmount) {
		t.Errorf("BasisAmount = %s, want %s (lines - allowance + charge)", tt.BasisAmount, expectedBasisAmount)
	}

	// Tax = 19% of 1400 = 266
	expectedTax := decimal.NewFromFloat(266.00)
	if !tt.CalculatedAmount.Equal(expectedTax) {
		t.Errorf("CalculatedAmount = %s, want %s", tt.CalculatedAmount, expectedTax)
	}
}

// TestUpdateApplicableTradeTax_MultipleCategories tests handling of multiple
// tax categories with document-level allowances/charges
func TestUpdateApplicableTradeTax_MultipleCategories(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromFloat(19),
				Total:                    decimal.NewFromFloat(1000.00),
			},
			{
				TaxCategoryCode:          "AE", // Reverse charge
				TaxRateApplicablePercent: decimal.NewFromFloat(0),
				Total:                    decimal.NewFromFloat(500.00),
			},
		},
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator:                       false,
				ActualAmount:                          decimal.NewFromFloat(100.00),
				CategoryTradeTaxCategoryCode:          "S",
				CategoryTradeTaxRateApplicablePercent: decimal.NewFromFloat(19),
			},
		},
	}

	inv.UpdateApplicableTradeTax(map[string]string{"AE": "Reverse charge"})

	// Should have two tax entries
	if len(inv.TradeTaxes) != 2 {
		t.Fatalf("Expected 2 TradeTax entries, got %d", len(inv.TradeTaxes))
	}

	// Find category S and AE
	var ttS, ttAE *TradeTax
	for i := range inv.TradeTaxes {
		switch inv.TradeTaxes[i].CategoryCode {
		case "S":
			ttS = &inv.TradeTaxes[i]
		case "AE":
			ttAE = &inv.TradeTaxes[i]
		}
	}

	if ttS == nil {
		t.Fatal("Category S not found in TradeTaxes")
	}
	if ttAE == nil {
		t.Fatal("Category AE not found in TradeTaxes")
	}

	// Category S: 1000 - 100 = 900
	expectedBasisS := decimal.NewFromFloat(900.00)
	if !ttS.BasisAmount.Equal(expectedBasisS) {
		t.Errorf("Category S BasisAmount = %s, want %s", ttS.BasisAmount, expectedBasisS)
	}

	// Category AE: 500 (no allowances/charges for this category)
	expectedBasisAE := decimal.NewFromFloat(500.00)
	if !ttAE.BasisAmount.Equal(expectedBasisAE) {
		t.Errorf("Category AE BasisAmount = %s, want %s", ttAE.BasisAmount, expectedBasisAE)
	}

	// Check exemption reason
	if ttAE.ExemptionReason != "Reverse charge" {
		t.Errorf("ExemptionReason = %q, want %q", ttAE.ExemptionReason, "Reverse charge")
	}
}

// TestUpdateApplicableTradeTax_AllowanceOnlyCategory tests that allowances
// can create a tax category even without invoice lines (edge case)
func TestUpdateApplicableTradeTax_AllowanceOnlyCategory(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{},
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator:                       false,
				ActualAmount:                          decimal.NewFromFloat(50.00),
				CategoryTradeTaxCategoryCode:          "S",
				CategoryTradeTaxRateApplicablePercent: decimal.NewFromFloat(19),
			},
		},
	}

	inv.UpdateApplicableTradeTax(map[string]string{})

	// Should create a tax entry for the allowance
	if len(inv.TradeTaxes) != 1 {
		t.Fatalf("Expected 1 TradeTax entry, got %d", len(inv.TradeTaxes))
	}

	tt := inv.TradeTaxes[0]

	// Basis = -50 (allowance with no lines)
	expectedBasis := decimal.NewFromFloat(-50.00)
	if !tt.BasisAmount.Equal(expectedBasis) {
		t.Errorf("BasisAmount = %s, want %s", tt.BasisAmount, expectedBasis)
	}

	// Tax = 19% of -50 = -9.50
	expectedTax := decimal.NewFromFloat(-9.50)
	if !tt.CalculatedAmount.Equal(expectedTax) {
		t.Errorf("CalculatedAmount = %s, want %s", tt.CalculatedAmount, expectedTax)
	}
}

// TestUpdateAllowancesAndCharges verifies the internal calculation function
func TestUpdateAllowancesAndCharges(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator: false,
				ActualAmount:    decimal.NewFromFloat(100),
			},
			{
				ChargeIndicator: false,
				ActualAmount:    decimal.NewFromFloat(50),
			},
			{
				ChargeIndicator: true,
				ActualAmount:    decimal.NewFromFloat(30),
			},
			{
				ChargeIndicator: true,
				ActualAmount:    decimal.NewFromFloat(20),
			},
		},
	}

	inv.updateAllowancesAndCharges()

	expectedAllowance := decimal.NewFromFloat(150)
	expectedCharge := decimal.NewFromFloat(50)

	if !inv.AllowanceTotal.Equal(expectedAllowance) {
		t.Errorf("AllowanceTotal = %s, want %s", inv.AllowanceTotal, expectedAllowance)
	}

	if !inv.ChargeTotal.Equal(expectedCharge) {
		t.Errorf("ChargeTotal = %s, want %s", inv.ChargeTotal, expectedCharge)
	}
}

// TestUpdateAllowancesAndCharges_Idempotent verifies idempotent behavior
func TestUpdateAllowancesAndCharges_Idempotent(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator: false,
				ActualAmount:    decimal.NewFromFloat(100),
			},
		},
	}

	inv.updateAllowancesAndCharges()
	first := inv.AllowanceTotal

	inv.updateAllowancesAndCharges()
	second := inv.AllowanceTotal

	if !first.Equal(second) {
		t.Errorf("updateAllowancesAndCharges not idempotent: first=%s, second=%s", first, second)
	}
}

// TestUpdateTotals_AutomaticallyCalculatesAllowancesAndCharges verifies that
// UpdateTotals() automatically calculates AllowanceTotal and ChargeTotal
// from SpecifiedTradeAllowanceCharge, making the API more intuitive
func TestUpdateTotals_AutomaticallyCalculatesAllowancesAndCharges(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{Total: decimal.NewFromFloat(1000.00)},
		},
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator: false,
				ActualAmount:    decimal.NewFromFloat(100.00),
				Reason:          "Volume discount",
			},
			{
				ChargeIndicator: false,
				ActualAmount:    decimal.NewFromFloat(50.00),
				Reason:          "Early payment",
			},
			{
				ChargeIndicator: true,
				ActualAmount:    decimal.NewFromFloat(30.00),
				Reason:          "Shipping",
			},
		},
		TradeTaxes: []TradeTax{
			{CalculatedAmount: decimal.NewFromFloat(166.60)}, // 19% of 880
		},
	}

	// User only needs to call UpdateTotals() - it handles everything
	inv.UpdateTotals()

	// Verify AllowanceTotal was calculated automatically
	expectedAllowanceTotal := decimal.NewFromFloat(150.00) // 100 + 50
	if !inv.AllowanceTotal.Equal(expectedAllowanceTotal) {
		t.Errorf("AllowanceTotal = %s, want %s (should be calculated automatically)",
			inv.AllowanceTotal, expectedAllowanceTotal)
	}

	// Verify ChargeTotal was calculated automatically
	expectedChargeTotal := decimal.NewFromFloat(30.00)
	if !inv.ChargeTotal.Equal(expectedChargeTotal) {
		t.Errorf("ChargeTotal = %s, want %s (should be calculated automatically)",
			inv.ChargeTotal, expectedChargeTotal)
	}

	// Verify TaxBasisTotal uses the calculated allowances/charges
	// LineTotal (1000) - AllowanceTotal (150) + ChargeTotal (30) = 880
	expectedTaxBasisTotal := decimal.NewFromFloat(880.00)
	if !inv.TaxBasisTotal.Equal(expectedTaxBasisTotal) {
		t.Errorf("TaxBasisTotal = %s, want %s (should use calculated allowances/charges)",
			inv.TaxBasisTotal, expectedTaxBasisTotal)
	}

	// Verify GrandTotal = TaxBasisTotal + TaxTotal = 880 + 166.60 = 1046.60
	expectedGrandTotal := decimal.NewFromFloat(1046.60)
	if !inv.GrandTotal.Equal(expectedGrandTotal) {
		t.Errorf("GrandTotal = %s, want %s", inv.GrandTotal, expectedGrandTotal)
	}
}

// TestUpdateTotals_IntegrationWithCalculations tests the complete calculation flow
// that users would typically follow when building an invoice programmatically
func TestUpdateTotals_IntegrationWithCalculations(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{
				Total:                    decimal.NewFromFloat(500.00),
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromFloat(19),
			},
			{
				Total:                    decimal.NewFromFloat(300.00),
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromFloat(19),
			},
		},
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator:                       false,
				ActualAmount:                          decimal.NewFromFloat(100.00),
				CategoryTradeTaxCategoryCode:          "S",
				CategoryTradeTaxRateApplicablePercent: decimal.NewFromFloat(19),
			},
			{
				ChargeIndicator:                       true,
				ActualAmount:                          decimal.NewFromFloat(50.00),
				CategoryTradeTaxCategoryCode:          "S",
				CategoryTradeTaxRateApplicablePercent: decimal.NewFromFloat(19),
			},
		},
		TotalPrepaid:   decimal.NewFromFloat(200.00),
		RoundingAmount: decimal.NewFromFloat(-0.25),
	}

	// Step 1: Calculate VAT breakdown from lines and document-level allowances/charges
	inv.UpdateApplicableTradeTax(map[string]string{})

	// Verify VAT was calculated correctly
	// Basis: (500 + 300) - 100 + 50 = 750
	// VAT: 750 × 19% = 142.50
	if len(inv.TradeTaxes) != 1 {
		t.Fatalf("Expected 1 TradeTax, got %d", len(inv.TradeTaxes))
	}
	expectedVATBasis := decimal.NewFromFloat(750.00)
	if !inv.TradeTaxes[0].BasisAmount.Equal(expectedVATBasis) {
		t.Errorf("VAT BasisAmount = %s, want %s", inv.TradeTaxes[0].BasisAmount, expectedVATBasis)
	}
	expectedVAT := decimal.NewFromFloat(142.50)
	if !inv.TradeTaxes[0].CalculatedAmount.Equal(expectedVAT) {
		t.Errorf("VAT CalculatedAmount = %s, want %s", inv.TradeTaxes[0].CalculatedAmount, expectedVAT)
	}

	// Step 2: Calculate all totals (including allowances/charges)
	inv.UpdateTotals()

	// Verify all totals
	// LineTotal = 500 + 300 = 800
	expectedLineTotal := decimal.NewFromFloat(800.00)
	if !inv.LineTotal.Equal(expectedLineTotal) {
		t.Errorf("LineTotal = %s, want %s", inv.LineTotal, expectedLineTotal)
	}

	// AllowanceTotal = 100 (calculated automatically)
	expectedAllowanceTotal := decimal.NewFromFloat(100.00)
	if !inv.AllowanceTotal.Equal(expectedAllowanceTotal) {
		t.Errorf("AllowanceTotal = %s, want %s", inv.AllowanceTotal, expectedAllowanceTotal)
	}

	// ChargeTotal = 50 (calculated automatically)
	expectedChargeTotal := decimal.NewFromFloat(50.00)
	if !inv.ChargeTotal.Equal(expectedChargeTotal) {
		t.Errorf("ChargeTotal = %s, want %s", inv.ChargeTotal, expectedChargeTotal)
	}

	// TaxBasisTotal = 800 - 100 + 50 = 750
	expectedTaxBasisTotal := decimal.NewFromFloat(750.00)
	if !inv.TaxBasisTotal.Equal(expectedTaxBasisTotal) {
		t.Errorf("TaxBasisTotal = %s, want %s", inv.TaxBasisTotal, expectedTaxBasisTotal)
	}

	// TaxTotal = 142.50
	expectedTaxTotal := decimal.NewFromFloat(142.50)
	if !inv.TaxTotal.Equal(expectedTaxTotal) {
		t.Errorf("TaxTotal = %s, want %s", inv.TaxTotal, expectedTaxTotal)
	}

	// GrandTotal = 750 + 142.50 = 892.50
	expectedGrandTotal := decimal.NewFromFloat(892.50)
	if !inv.GrandTotal.Equal(expectedGrandTotal) {
		t.Errorf("GrandTotal = %s, want %s", inv.GrandTotal, expectedGrandTotal)
	}

	// DuePayableAmount = 892.50 - 200 + (-0.25) = 692.25
	expectedDuePayable := decimal.NewFromFloat(692.25)
	if !inv.DuePayableAmount.Equal(expectedDuePayable) {
		t.Errorf("DuePayableAmount = %s, want %s", inv.DuePayableAmount, expectedDuePayable)
	}
}

// TestUpdateTotals_NoAllowancesOrCharges verifies UpdateTotals works correctly
// when there are no document-level allowances or charges
func TestUpdateTotals_NoAllowancesOrCharges(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{Total: decimal.NewFromFloat(100.00)},
		},
		TradeTaxes: []TradeTax{
			{CalculatedAmount: decimal.NewFromFloat(19.00)},
		},
		// No SpecifiedTradeAllowanceCharge
	}

	inv.UpdateTotals()

	// AllowanceTotal should be zero
	if !inv.AllowanceTotal.IsZero() {
		t.Errorf("AllowanceTotal = %s, want 0 (no allowances provided)", inv.AllowanceTotal)
	}

	// ChargeTotal should be zero
	if !inv.ChargeTotal.IsZero() {
		t.Errorf("ChargeTotal = %s, want 0 (no charges provided)", inv.ChargeTotal)
	}

	// TaxBasisTotal should equal LineTotal
	if !inv.TaxBasisTotal.Equal(inv.LineTotal) {
		t.Errorf("TaxBasisTotal = %s, want %s (LineTotal with no adjustments)",
			inv.TaxBasisTotal, inv.LineTotal)
	}
}

// TestUpdateApplicableTradeTax_BasisAmountRounding tests that BasisAmount is rounded
// to 2 decimal places to comply with BR-DEC-19 (Bug #4)
// This reproduces the bug where BasisAmount can have more than 2 decimal places,
// violating BR-DEC-19 and causing validation inconsistencies
func TestUpdateApplicableTradeTax_BasisAmountRounding(t *testing.T) {
	// Create invoice with line totals that sum to a value with > 2 decimals
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromFloat(19),
				Total:                    decimal.NewFromFloat(100.333), // 3 decimals
			},
			{
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromFloat(19),
				Total:                    decimal.NewFromFloat(200.777), // 3 decimals
			},
		},
	}

	inv.UpdateApplicableTradeTax(map[string]string{})

	if len(inv.TradeTaxes) != 1 {
		t.Fatalf("Expected 1 TradeTax entry, got %d", len(inv.TradeTaxes))
	}

	tt := inv.TradeTaxes[0]

	// BUG: BasisAmount should be rounded to 2 decimals per BR-DEC-19
	// Sum is 100.333 + 200.777 = 301.110 which should be rounded to 301.11
	expectedBasis := decimal.NewFromFloat(301.11)

	// Check if BasisAmount has at most 2 decimal places (BR-DEC-19)
	if !hasMaxDecimals(tt.BasisAmount, 2) {
		t.Errorf("BasisAmount has more than 2 decimal places: %s (violates BR-DEC-19)", tt.BasisAmount.String())
	}

	// Verify the rounded value
	if !tt.BasisAmount.Equal(expectedBasis) {
		t.Errorf("BasisAmount = %s, want %s (should be rounded to 2 decimals)", tt.BasisAmount.String(), expectedBasis.String())
	}

	// Verify CalculatedAmount is also correctly rounded
	// 301.11 × 19% = 57.2109, rounded to 57.21
	expectedTax := decimal.NewFromFloat(57.21)
	if !tt.CalculatedAmount.Equal(expectedTax) {
		t.Errorf("CalculatedAmount = %s, want %s", tt.CalculatedAmount.String(), expectedTax.String())
	}
}

// TestUpdateApplicableTradeTax_ValidationConsistency tests that the BasisAmount
// calculated by UpdateApplicableTradeTax matches the BasisAmount calculated by
// BR-S-8 validation (Bug #4)
func TestUpdateApplicableTradeTax_ValidationConsistency(t *testing.T) {
	inv := &Invoice{
		GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
		InvoiceLines: []InvoiceLine{
			{
				TaxCategoryCode:          "S",
				TaxRateApplicablePercent: decimal.NewFromFloat(19),
				Total:                    decimal.NewFromFloat(100.335),
			},
		},
		SpecifiedTradeAllowanceCharge: []AllowanceCharge{
			{
				ChargeIndicator:                       false,
				ActualAmount:                          decimal.NewFromFloat(10.225),
				CategoryTradeTaxCategoryCode:          "S",
				CategoryTradeTaxRateApplicablePercent: decimal.NewFromFloat(19),
			},
		},
	}

	inv.UpdateApplicableTradeTax(map[string]string{})

	// Simulate what BR-S-8 validation does
	tt := inv.TradeTaxes[0]
	calculatedBasis := decimal.Zero
	for _, line := range inv.InvoiceLines {
		if line.TaxCategoryCode == "S" && line.TaxRateApplicablePercent.Equal(tt.Percent) {
			calculatedBasis = calculatedBasis.Add(line.Total)
		}
	}
	for _, ac := range inv.SpecifiedTradeAllowanceCharge {
		if ac.CategoryTradeTaxCategoryCode == "S" && ac.CategoryTradeTaxRateApplicablePercent.Equal(tt.Percent) {
			if ac.ChargeIndicator {
				calculatedBasis = calculatedBasis.Add(ac.ActualAmount)
			} else {
				calculatedBasis = calculatedBasis.Sub(ac.ActualAmount)
			}
		}
	}
	calculatedBasis = calculatedBasis.Round(2) // BR-S-8 rounds for comparison

	// BUG: Without rounding in UpdateApplicableTradeTax, these won't match
	// UpdateApplicableTradeTax gives: 100.335 - 10.225 = 90.110 (3 decimals)
	// BR-S-8 validation expects: 90.11 (2 decimals)
	if !tt.BasisAmount.Equal(calculatedBasis) {
		t.Errorf("BasisAmount mismatch: UpdateApplicableTradeTax=%s, BR-S-8 validation=%s (should be equal)",
			tt.BasisAmount.String(), calculatedBasis.String())
	}
}

// TestUpdateApplicableTradeTax_RoundHalfUpVAT tests that VAT amounts are correctly
// rounded using "round half up" (commercial rounding) instead of banker's rounding.
// This test reproduces the issue from GitHub issue #51.
//
// Example: 182,631.82 EUR at 19% VAT rate
// - Calculation: 182631.82 * 0.19 = 34,700.0458
// - With banker's rounding: 34,700.04 (incorrect, rounds to even)
// - With round half up: 34,700.05 (correct, rounds up when ≥ 5)
func TestUpdateApplicableTradeTax_RoundHalfUpVAT(t *testing.T) {
	tests := []struct {
		name        string
		basisAmount string
		rate        float64
		expectedVAT string
	}{
		{
			name:        "Issue #51: 182631.82 at 19%",
			basisAmount: "182631.82",
			rate:        19.0,
			expectedVAT: "34700.05", // Not 34700.04 (banker's rounding would give .04)
		},
		{
			name:        "Round down case",
			basisAmount: "100.00",
			rate:        19.0,
			expectedVAT: "19.00",
		},
		{
			name:        "Round up at .005",
			basisAmount: "10.00",
			rate:        19.5,
			expectedVAT: "1.95", // 10 * 0.195 = 1.95 exactly
		},
		{
			name:        "Round up at .006",
			basisAmount: "100.03",
			rate:        19.0,
			expectedVAT: "19.01", // 100.03 * 0.19 = 19.0057, rounds to 19.01
		},
		{
			name:        "Round down at .004",
			basisAmount: "100.02",
			rate:        19.0,
			expectedVAT: "19.00", // 100.02 * 0.19 = 19.0038, rounds to 19.00
		},
		{
			name:        "Exactly at .005 boundary",
			basisAmount: "52.63",
			rate:        19.0,
			expectedVAT: "10.00", // 52.63 * 0.19 = 9.9997 ≈ 10.00, rounds to 10.00
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			basis, _ := decimal.NewFromString(tt.basisAmount)
			expectedVAT, _ := decimal.NewFromString(tt.expectedVAT)

			inv := &Invoice{
				GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
				InvoiceLines: []InvoiceLine{
					{
						TaxCategoryCode:          "S",
						TaxRateApplicablePercent: decimal.NewFromFloat(tt.rate),
						Total:                    basis,
					},
				},
			}

			inv.UpdateApplicableTradeTax(map[string]string{})

			if len(inv.TradeTaxes) != 1 {
				t.Fatalf("Expected 1 trade tax, got %d", len(inv.TradeTaxes))
			}

			actualVAT := inv.TradeTaxes[0].CalculatedAmount
			if !actualVAT.Equal(expectedVAT) {
				t.Errorf("VAT amount = %s, want %s (basis %s × rate %s%%)",
					actualVAT.String(), expectedVAT.String(), tt.basisAmount, decimal.NewFromFloat(tt.rate).String())
			}
		})
	}
}

// TestRoundHalfUp tests the roundHalfUp helper function directly
func TestRoundHalfUp(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		places   int32
		expected string
	}{
		{"Round up at .005", "34700.0458", 2, "34700.05"},
		{"Round down at .004", "34700.0448", 2, "34700.04"},
		{"Exactly .005", "1.005", 2, "1.01"},
		{"Exactly .015", "1.015", 2, "1.02"},
		{"Exactly .025", "1.025", 2, "1.03"},
		{"Negative round up", "-34700.0458", 2, "-34700.05"},
		{"Negative round down", "-34700.0448", 2, "-34700.04"},
		{"Negative exactly .005", "-1.005", 2, "-1.01"},
		{"Round to 1 place", "1.25", 1, "1.3"},
		{"Round to 0 places", "1.5", 0, "2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, _ := decimal.NewFromString(tt.value)
			expected, _ := decimal.NewFromString(tt.expected)
			result := roundHalfUp(value, tt.places)
			if !result.Equal(expected) {
				t.Errorf("roundHalfUp(%s, %d) = %s, want %s",
					tt.value, tt.places, result.String(), tt.expected)
			}
		})
	}
}

// TestUpdateTotals_BRCORules is a comprehensive table-driven test that validates
// all BR-CO business rules for total calculations
func TestUpdateTotals_BRCORules(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                  string
		lines                 []InvoiceLine
		allowancesCharges     []AllowanceCharge
		tradeTaxes            []TradeTax
		totalPrepaid          decimal.Decimal
		roundingAmount        decimal.Decimal
		expectedLineTotal     decimal.Decimal
		expectedTaxBasisTotal decimal.Decimal
		expectedGrandTotal    decimal.Decimal
		expectedDuePayable    decimal.Decimal
	}{
		{
			name: "BR-CO-10: Simple line total",
			lines: []InvoiceLine{
				{Total: decimal.NewFromInt(100)},
				{Total: decimal.NewFromInt(200)},
			},
			tradeTaxes: []TradeTax{
				{CalculatedAmount: decimal.NewFromInt(57)},
			},
			expectedLineTotal:     decimal.NewFromInt(300),
			expectedTaxBasisTotal: decimal.NewFromInt(300),
			expectedGrandTotal:    decimal.NewFromInt(357),
			expectedDuePayable:    decimal.NewFromInt(357),
		},
		{
			name: "BR-CO-13: With allowances and charges",
			lines: []InvoiceLine{
				{Total: decimal.NewFromInt(1000)},
			},
			allowancesCharges: []AllowanceCharge{
				{ChargeIndicator: false, ActualAmount: decimal.NewFromInt(100)}, // Allowance
				{ChargeIndicator: true, ActualAmount: decimal.NewFromInt(50)},   // Charge
			},
			tradeTaxes: []TradeTax{
				{CalculatedAmount: decimal.RequireFromString("180.50")}, // 19% of 950
			},
			expectedLineTotal:     decimal.NewFromInt(1000),
			expectedTaxBasisTotal: decimal.NewFromInt(950), // 1000 - 100 + 50
			expectedGrandTotal:    decimal.RequireFromString("1130.50"),
			expectedDuePayable:    decimal.RequireFromString("1130.50"),
		},
		{
			name: "BR-CO-15: GrandTotal calculation",
			lines: []InvoiceLine{
				{Total: decimal.NewFromInt(500)},
			},
			tradeTaxes: []TradeTax{
				{CalculatedAmount: decimal.NewFromInt(95)},
			},
			expectedLineTotal:     decimal.NewFromInt(500),
			expectedTaxBasisTotal: decimal.NewFromInt(500),
			expectedGrandTotal:    decimal.NewFromInt(595), // TaxBasisTotal + TaxTotal
			expectedDuePayable:    decimal.NewFromInt(595),
		},
		{
			name: "BR-CO-16: With prepaid and rounding",
			lines: []InvoiceLine{
				{Total: decimal.NewFromInt(100)},
			},
			tradeTaxes: []TradeTax{
				{CalculatedAmount: decimal.NewFromInt(19)},
			},
			totalPrepaid:          decimal.NewFromInt(50),
			roundingAmount:        decimal.RequireFromString("-0.14"),
			expectedLineTotal:     decimal.NewFromInt(100),
			expectedTaxBasisTotal: decimal.NewFromInt(100),
			expectedGrandTotal:    decimal.NewFromInt(119),
			expectedDuePayable:    decimal.RequireFromString("68.86"), // 119 - 50 - 0.14
		},
		{
			name: "All BR-CO rules combined",
			lines: []InvoiceLine{
				{Total: decimal.NewFromInt(500)},
				{Total: decimal.NewFromInt(300)},
			},
			allowancesCharges: []AllowanceCharge{
				{ChargeIndicator: false, ActualAmount: decimal.NewFromInt(50)},
				{ChargeIndicator: true, ActualAmount: decimal.NewFromInt(25)},
			},
			tradeTaxes: []TradeTax{
				{CalculatedAmount: decimal.RequireFromString("147.25")}, // 19% of 775
			},
			totalPrepaid:          decimal.NewFromInt(200),
			roundingAmount:        decimal.RequireFromString("0.05"),
			expectedLineTotal:     decimal.NewFromInt(800),
			expectedTaxBasisTotal: decimal.NewFromInt(775), // 800 - 50 + 25
			expectedGrandTotal:    decimal.RequireFromString("922.25"),
			expectedDuePayable:    decimal.RequireFromString("722.30"), // 922.25 - 200 + 0.05
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := &Invoice{
				GuidelineSpecifiedDocumentContextParameter: SpecEN16931,
				InvoiceLines:                  tt.lines,
				SpecifiedTradeAllowanceCharge: tt.allowancesCharges,
				TradeTaxes:                    tt.tradeTaxes,
				TotalPrepaid:                  tt.totalPrepaid,
				RoundingAmount:                tt.roundingAmount,
			}

			inv.UpdateTotals()

			// BR-CO-10: LineTotal
			if !inv.LineTotal.Equal(tt.expectedLineTotal) {
				t.Errorf("LineTotal = %s, want %s (BR-CO-10)", inv.LineTotal, tt.expectedLineTotal)
			}

			// BR-CO-13: TaxBasisTotal
			if !inv.TaxBasisTotal.Equal(tt.expectedTaxBasisTotal) {
				t.Errorf("TaxBasisTotal = %s, want %s (BR-CO-13)", inv.TaxBasisTotal, tt.expectedTaxBasisTotal)
			}

			// BR-CO-15: GrandTotal
			if !inv.GrandTotal.Equal(tt.expectedGrandTotal) {
				t.Errorf("GrandTotal = %s, want %s (BR-CO-15)", inv.GrandTotal, tt.expectedGrandTotal)
			}

			// BR-CO-16: DuePayableAmount
			if !inv.DuePayableAmount.Equal(tt.expectedDuePayable) {
				t.Errorf("DuePayableAmount = %s, want %s (BR-CO-16)", inv.DuePayableAmount, tt.expectedDuePayable)
			}
		})
	}
}

// Benchmark tests for calculation performance

// BenchmarkUpdateApplicableTradeTax benchmarks VAT calculation performance
func BenchmarkUpdateApplicableTradeTax(b *testing.B) {
	// Load a sample invoice
	data, err := os.ReadFile("testdata/cii/en16931/CII_example1.xml")
	if err != nil {
		b.Skipf("File not found: %v", err)
	}

	inv, err := ParseReader(bytes.NewReader(data))
	if err != nil {
		b.Fatalf("Failed to parse: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		inv.UpdateApplicableTradeTax(nil)
	}
}

// BenchmarkUpdateTotals benchmarks totals calculation performance
func BenchmarkUpdateTotals(b *testing.B) {
	// Load a sample invoice
	data, err := os.ReadFile("testdata/cii/en16931/CII_example1.xml")
	if err != nil {
		b.Skipf("File not found: %v", err)
	}

	inv, err := ParseReader(bytes.NewReader(data))
	if err != nil {
		b.Fatalf("Failed to parse: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		inv.UpdateTotals()
	}
}

// BenchmarkCalculateBoth benchmarks both calculation functions together
func BenchmarkCalculateBoth(b *testing.B) {
	// Load a sample invoice
	data, err := os.ReadFile("testdata/cii/en16931/CII_example1.xml")
	if err != nil {
		b.Skipf("File not found: %v", err)
	}

	inv, err := ParseReader(bytes.NewReader(data))
	if err != nil {
		b.Fatalf("Failed to parse: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		inv.UpdateApplicableTradeTax(nil)
		inv.UpdateTotals()
	}
}

// TestUpdateApplicableTradeTax_KeepsTaxPoint checks that the tax point date
// (BT-7) and its code (BT-8) survive the recalculation of the VAT breakdown.
func TestUpdateApplicableTradeTax_KeepsTaxPoint(t *testing.T) {
	date1 := time.Date(2025, 2, 28, 0, 0, 0, 0, time.UTC)
	date2 := time.Date(2025, 3, 31, 0, 0, 0, 0, time.UTC)
	tax := func(percent int64, date time.Time, code string) TradeTax {
		return TradeTax{CategoryCode: "S", Percent: decimal.NewFromInt(percent), TaxPointDate: date, DueDateTypeCode: code}
	}
	none := time.Time{}

	for _, tc := range []struct {
		name     string
		previous []TradeTax
		lines    []int64 // VAT rates of the invoice lines
		want     []TradeTax
	}{
		{"no values", []TradeTax{tax(19, none, "")}, []int64{19, 7}, []TradeTax{tax(19, none, ""), tax(7, none, "")}},
		{"no previous breakdown", nil, []int64{19}, []TradeTax{tax(19, none, "")}},
		{"same entries", []TradeTax{tax(19, none, "29"), tax(7, none, "29")}, []int64{19, 7}, []TradeTax{tax(19, none, "29"), tax(7, none, "29")}},
		{"date in one entry only, as in CII", []TradeTax{tax(7, none, ""), tax(19, date1, "")}, []int64{19, 7}, []TradeTax{tax(19, date1, ""), tax(7, none, "")}},
		{"different dates, Extended", []TradeTax{tax(7, date1, ""), tax(19, date2, "")}, []int64{19, 7}, []TradeTax{tax(19, date2, ""), tax(7, date1, "")}},
		{"new entry", []TradeTax{tax(19, none, "5")}, []int64{19, 7}, []TradeTax{tax(19, none, "5"), tax(7, none, "5")}},
		{"entry with the date removed", []TradeTax{tax(19, date1, ""), tax(7, none, "")}, []int64{7}, []TradeTax{tax(7, date1, "")}},
		{"no lines left", []TradeTax{tax(19, date1, "")}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := Invoice{TradeTaxes: tc.previous}
			for _, rate := range tc.lines {
				inv.InvoiceLines = append(inv.InvoiceLines, InvoiceLine{
					TaxCategoryCode: "S", TaxRateApplicablePercent: decimal.NewFromInt(rate), Total: decimal.NewFromInt(100),
				})
			}
			// The second call must not change the result.
			for range 2 {
				inv.UpdateApplicableTradeTax(nil)
				if len(inv.TradeTaxes) != len(tc.want) {
					t.Fatalf("got %d entries, want %d", len(inv.TradeTaxes), len(tc.want))
				}
				for i, want := range tc.want {
					got := inv.TradeTaxes[i]
					if !got.Percent.Equal(want.Percent) || !got.TaxPointDate.Equal(want.TaxPointDate) || got.DueDateTypeCode != want.DueDateTypeCode {
						t.Errorf("entry %d: got %s%% %v %q, want %s%% %v %q", i,
							got.Percent, got.TaxPointDate, got.DueDateTypeCode, want.Percent, want.TaxPointDate, want.DueDateTypeCode)
					}
				}
			}
		})
	}
}

// TestUpdateApplicableTradeTax_KeepsExemptionReason checks that the exemption
// reason text (BT-120) and its code (BT-121) survive the recalculation of the
// VAT breakdown.
func TestUpdateApplicableTradeTax_KeepsExemptionReason(t *testing.T) {
	const code = "VATEX-EU-132-1B"
	tax := func(category string, percent int64, reason, code string) TradeTax {
		return TradeTax{CategoryCode: category, Percent: decimal.NewFromInt(percent), ExemptionReason: reason, ExemptionReasonCode: code}
	}

	for _, tc := range []struct {
		name     string
		previous []TradeTax
		reasons  map[string]string
		want     TradeTax // also has the category and rate of the invoice line
	}{
		{"text and code", []TradeTax{tax("E", 0, "Medical", code)}, nil, tax("E", 0, "Medical", code)},
		{"code only", []TradeTax{tax("E", 0, "", code)}, nil, tax("E", 0, "", code)},
		{"text only", []TradeTax{tax("E", 0, "Medical", "")}, nil, tax("E", 0, "Medical", "")},
		{"same text given", []TradeTax{tax("E", 0, "Medical", code)}, map[string]string{"E": "Medical"}, tax("E", 0, "Medical", code)},
		{"text added to the code", []TradeTax{tax("E", 0, "", code)}, map[string]string{"E": "Medical"}, tax("E", 0, "Medical", code)},
		{"text replaced", []TradeTax{tax("E", 0, "Medical", code)}, map[string]string{"E": "Education"}, tax("E", 0, "Education", "")},
		{"text for another category", []TradeTax{tax("E", 0, "Medical", code)}, map[string]string{"AE": "Reverse charge"}, tax("E", 0, "Medical", code)},
		{"no previous breakdown", nil, map[string]string{"E": "Medical"}, tax("E", 0, "Medical", "")},
		{"category changed", []TradeTax{tax("AE", 0, "Reverse charge", "VATEX-EU-AE")}, nil, tax("E", 0, "", "")},
		{"second entry", []TradeTax{tax("S", 19, "", ""), tax("E", 0, "Medical", code)}, nil, tax("E", 0, "Medical", code)},
		{"zero rated, no reason allowed", []TradeTax{tax("Z", 0, "Medical", code)}, nil, tax("Z", 0, "", "")},
		{"standard rated, no reason allowed", []TradeTax{tax("S", 19, "Medical", code)}, nil, tax("S", 19, "", "")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := Invoice{
				TradeTaxes: tc.previous,
				InvoiceLines: []InvoiceLine{{
					TaxCategoryCode: tc.want.CategoryCode, TaxRateApplicablePercent: tc.want.Percent, Total: decimal.NewFromInt(100),
				}},
			}
			// The second call must not change the result.
			for range 2 {
				inv.UpdateApplicableTradeTax(tc.reasons)
				if len(inv.TradeTaxes) != 1 {
					t.Fatalf("got %d entries, want 1", len(inv.TradeTaxes))
				}
				got := inv.TradeTaxes[0]
				if got.ExemptionReason != tc.want.ExemptionReason || got.ExemptionReasonCode != tc.want.ExemptionReasonCode {
					t.Errorf("got reason %q, code %q, want %q, %q", got.ExemptionReason, got.ExemptionReasonCode, tc.want.ExemptionReason, tc.want.ExemptionReasonCode)
				}
			}
		})
	}
}

// TestUpdateApplicableTradeTax_ExemptionReasonParsed recalculates a parsed
// invoice, which must not get new violations.
func TestUpdateApplicableTradeTax_ExemptionReasonParsed(t *testing.T) {
	inv, err := ParseXMLFile("testdata/cii/xrechnung/XRechnung-O.xml")
	if err != nil {
		t.Fatal(err)
	}
	want := inv.TradeTaxes[0]
	if want.ExemptionReasonCode == "" {
		t.Fatal("test file has no BT-121")
	}
	if err := inv.Validate(); err != nil {
		t.Fatal(err)
	}
	inv.UpdateApplicableTradeTax(nil)
	if got := inv.TradeTaxes[0]; got.ExemptionReason != want.ExemptionReason || got.ExemptionReasonCode != want.ExemptionReasonCode {
		t.Errorf("got reason %q, code %q, want %q, %q", got.ExemptionReason, got.ExemptionReasonCode, want.ExemptionReason, want.ExemptionReasonCode)
	}
	if err := inv.Validate(); err != nil {
		t.Error(err)
	}
}
