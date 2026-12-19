package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/speedata/einvoice"
)

// Result represents the validation result for JSON output
type Result struct {
	Invoice    *InvoiceRef `json:"invoice,omitempty"`
	File       string      `json:"file"`
	Error      string      `json:"error,omitempty"`
	Violations []Violation `json:"violations,omitempty"`
	Warnings   []Violation `json:"warnings,omitempty"`
	// Checked is false if no business rules were applied because the
	// specification identifier (BT-24) is missing or unknown.
	Checked bool `json:"checked"`
	// Valid is true if the invoice was checked and has no violations.
	Valid bool `json:"valid"`
}

// Violation represents a business rule violation or warning
type Violation struct {
	Rule        string   `json:"rule"`
	Description string   `json:"description,omitempty"`
	Text        string   `json:"text"`
	Location    string   `json:"location,omitempty"`
	Fields      []string `json:"fields,omitempty"`
}

// InvoiceRef contains basic invoice metadata
type InvoiceRef struct {
	Number        string `json:"number,omitempty"`
	Date          string `json:"date,omitempty"`
	Total         string `json:"total,omitempty"`
	Specification string `json:"specification,omitempty"` // BT-24
}

func runValidate(args []string) int {
	// Parse flags for the validate subcommand
	validateFlags := flag.NewFlagSet("validate", flag.ExitOnError)
	var format string
	var verbose bool
	validateFlags.StringVar(&format, "format", "text", "Output format: text, json")
	validateFlags.BoolVar(&verbose, "verbose", false, "Show detailed rule descriptions and all fields")
	validateFlags.Usage = validateUsage
	_ = validateFlags.Parse(args)

	// Require exactly one file argument
	if validateFlags.NArg() != 1 {
		validateUsage()
		return exitError
	}

	filename := validateFlags.Arg(0)

	// Validate the invoice
	result := validateInvoice(filename)

	// Output results
	switch format {
	case "json":
		outputJSON(result)
	case "text":
		outputText(result, verbose)
	default:
		fmt.Fprintf(os.Stderr, "Error: unknown format %q (use 'text' or 'json')\n", format)
		return exitError
	}

	// Return appropriate exit code
	if result.Error != "" {
		return exitError
	}
	if len(result.Violations) > 0 {
		return exitViolations
	}
	if !result.Checked {
		return exitNotChecked
	}
	return exitOK
}

func validateInvoice(filename string) Result {
	result := Result{
		File: filename,
	}

	// Parse the invoice (XML or PDF)
	invoice, pdf, err := parseInvoiceOrPDF(filename)
	if err != nil {
		result.Error = fmt.Sprintf("Failed to parse invoice: %v", err)
		return result
	}

	// Extract basic invoice metadata
	result.Invoice = &InvoiceRef{
		Number:        invoice.InvoiceNumber,
		Date:          invoice.InvoiceDate.Format("2006-01-02"),
		Total:         invoice.GrandTotal.String(),
		Specification: string(invoice.GuidelineSpecifiedDocumentContextParameter),
	}

	// Validate the invoice
	// Validate() automatically detects which rules to apply based on:
	// - Specification identifier (BT-24) for PEPPOL detection
	// - Seller country for country-specific rules
	// It returns nil without checking anything if BT-24 is missing or unknown.
	result.Checked = invoice.CanValidate()
	validationErr := invoice.Validate()

	// Warnings ("should" rules) never make an invoice invalid, but they are
	// reported in both cases.
	result.Warnings = toViolations(invoice.Warnings())

	if validationErr != nil {
		ve, ok := validationErr.(*einvoice.ValidationError)
		if !ok {
			result.Error = fmt.Sprintf("Validation failed: %v", validationErr)
			return result
		}
		result.Violations = toViolations(ve.Violations())
	}

	// For a PDF, check how the XML is embedded (BR-HYBRID-*).
	if pdf != nil {
		violations, warnings := checkHybridPDF(pdf, invoice)
		result.Violations = append(result.Violations, violations...)
		result.Warnings = append(result.Warnings, warnings...)
	}

	result.Valid = result.Checked && len(result.Violations) == 0
	return result
}

// toViolations converts semantic errors of the library into the output
// representation.
func toViolations(semanticErrors []einvoice.SemanticError) []Violation {
	if len(semanticErrors) == 0 {
		return nil
	}
	out := make([]Violation, len(semanticErrors))
	for i, se := range semanticErrors {
		out[i] = Violation{
			Rule:        se.Rule.Code,
			Fields:      se.Rule.Fields,
			Description: se.Rule.Description,
			Text:        se.Text,
			Location:    se.Location,
		}
	}
	return out
}

func outputText(result Result, verbose bool) {
	if result.Error != "" {
		fmt.Fprintf(os.Stderr, "Error: %s\n", result.Error)
		return
	}

	switch {
	case len(result.Violations) > 0:
		fmt.Printf("✗ Invoice %s has %d violation(s):\n", result.Invoice.Number, len(result.Violations))
		printViolations(result.Violations, verbose)
		if !result.Checked {
			// Violations of the PDF checks only
			fmt.Printf("? The invoice data was not checked: %s\n", notCheckedReason(result.Invoice))
		}
	case !result.Checked:
		fmt.Printf("? Invoice %s was not checked: %s\n", result.Invoice.Number, notCheckedReason(result.Invoice))
	default:
		fmt.Printf("✓ Invoice %s is valid\n", result.Invoice.Number)
	}

	if len(result.Warnings) > 0 {
		fmt.Printf("⚠ %d warning(s):\n", len(result.Warnings))
		printViolations(result.Warnings, verbose)
	}
}

// notCheckedReason explains why no business rules were applied.
func notCheckedReason(invoice *InvoiceRef) string {
	if invoice.Specification == "" {
		return "the specification identifier (BT-24) is missing"
	}
	return fmt.Sprintf("unknown specification identifier (BT-24) %q", invoice.Specification)
}

// printViolations writes one entry per violation or warning.
func printViolations(violations []Violation, verbose bool) {
	for _, violation := range violations {
		if verbose {
			// Verbose mode: show full details
			fmt.Printf("  - %s: %s\n", violation.Rule, violation.Text)
			if violation.Description != "" {
				fmt.Printf("    Specification: %s\n", violation.Description)
			}
			if len(violation.Fields) > 0 {
				fmt.Printf("    Fields: %s\n", formatFields(violation.Fields))
			}
		} else {
			// Normal mode: show primary field inline
			primaryField := ""
			if len(violation.Fields) > 0 {
				primaryField = fmt.Sprintf(" (%s)", violation.Fields[0])
			}
			fmt.Printf("  - %s%s: %s\n", violation.Rule, primaryField, violation.Text)
		}
	}
}

// formatFields joins field identifiers with commas
func formatFields(fields []string) string {
	return strings.Join(fields, ", ")
}

func outputJSON(result Result) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding JSON: %v\n", err)
	}
}

func validateUsage() {
	fmt.Fprintf(os.Stderr, `Usage: einvoice validate [options] <file>

Validates an electronic invoice against business rules.

Supports both XML and ZUGFeRD/Factur-X PDF formats.

The validator automatically detects which rules to apply based on:
  - Specification identifier (BT-24) for PEPPOL BIS Billing 3.0
  - Seller country for country-specific rules (DK, IT, NL, NO, SE)

Invoices are validated against EN 16931 core rules. Additional validation
rules (PEPPOL, country-specific) are applied automatically when detected.
An invoice whose specification identifier (BT-24) is missing or does not refer
to EN 16931, Factur-X or ZUGFeRD is not checked.

For a ZUGFeRD/Factur-X PDF, the embedding of the XML is checked as well
(BR-HYBRID-* rules): the XMP metadata (fx:ConformanceLevel matching the
profile, fx:DocumentFileName, fx:Version, PDF/A part), the name of the
embedded file and its AFRelationship.

Warnings (recommendations such as a line net amount that does not match
quantity × price) are reported but do not make the invoice invalid.

Options:
  --format string   Output format: text, json (default "text")
  --verbose         Show detailed rule descriptions and all fields
  --help            Show this help message

Exit codes:
  0  Invoice is valid
  1  Error occurred (file not found, parse error, etc.)
  2  Invoice has validation violations
  3  Invoice was not checked (BT-24 missing or unknown)

Examples:
  einvoice validate invoice.xml
  einvoice validate invoice.pdf
  einvoice validate --verbose invoice.xml
  einvoice validate --format json invoice.pdf
`)
}
