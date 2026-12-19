package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateInvoice(t *testing.T) {
	tests := []struct {
		name          string
		filename      string
		wantValid     bool
		wantError     bool
		wantViolation bool
	}{
		{
			name:      "valid invoice from testdata",
			filename:  "../../testdata/cii/en16931/zugferd_2p0_EN16931_1_Teilrechnung.xml",
			wantValid: false, // We don't know if this is valid without checking
			wantError: false,
		},
		{
			name:      "non-existent file",
			filename:  "non_existent_file.xml",
			wantValid: false,
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := validateInvoice(tt.filename)

			if tt.wantError {
				if result.Error == "" {
					t.Errorf("validateInvoice() expected error, got none")
				}
				return
			}

			if result.Error != "" {
				t.Errorf("validateInvoice() unexpected error: %v", result.Error)
				return
			}

			// For valid test case file, just verify we got some result
			if result.Invoice == nil {
				t.Errorf("validateInvoice() invoice metadata is nil")
			}
		})
	}
}

func TestValidateInvoice_MalformedXML(t *testing.T) {
	// Create a temporary malformed XML file
	tmpfile, err := os.CreateTemp("", "malformed-*.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(tmpfile.Name()) }()

	if _, err := tmpfile.WriteString("<invalid>xml</wrong>"); err != nil {
		t.Fatal(err)
	}
	_ = tmpfile.Close()

	result := validateInvoice(tmpfile.Name())

	if result.Error == "" {
		t.Error("validateInvoice() expected error for malformed XML, got none")
	}

	if !strings.Contains(result.Error, "parse") {
		t.Errorf("validateInvoice() error should mention parsing, got: %v", result.Error)
	}
}

func TestOutputJSON(t *testing.T) {
	result := Result{
		File:  "test.xml",
		Valid: false,
		Invoice: &InvoiceRef{
			Number: "INV-001",
			Date:   "2024-01-15",
			Total:  "1000.00",
		},
		Violations: []Violation{
			{Rule: "BR-1", Text: "violation 1"},
			{Rule: "BR-2", Text: "violation 2"},
		},
	}

	// Capture stdout
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	outputJSON(result)

	_ = w.Close()
	os.Stdout = oldStdout

	var buf strings.Builder
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	// Verify it's valid JSON
	var decoded Result
	if err := json.Unmarshal([]byte(output), &decoded); err != nil {
		t.Errorf("outputJSON() produced invalid JSON: %v", err)
	}

	// Verify content
	if decoded.File != "test.xml" {
		t.Errorf("outputJSON() file = %v, want %v", decoded.File, "test.xml")
	}
	if decoded.Valid != false {
		t.Errorf("outputJSON() valid = %v, want %v", decoded.Valid, false)
	}
	if len(decoded.Violations) != 2 {
		t.Errorf("outputJSON() violations count = %v, want %v", len(decoded.Violations), 2)
	}
}

func TestOutputText(t *testing.T) {
	tests := []struct {
		name       string
		result     Result
		wantStderr bool
		wantOutput string
	}{
		{
			name: "valid invoice",
			result: Result{
				File:    "test.xml",
				Checked: true,
				Valid:   true,
				Invoice: &InvoiceRef{
					Number: "INV-001",
				},
			},
			wantStderr: false,
			wantOutput: "✓ Invoice INV-001 is valid",
		},
		{
			name: "invalid invoice with violations",
			result: Result{
				File:  "test.xml",
				Valid: false,
				Invoice: &InvoiceRef{
					Number: "INV-002",
				},
				Violations: []Violation{
					{Rule: "BR-1", Text: "violation"},
				},
			},
			wantStderr: false,
			wantOutput: "✗ Invoice INV-002 has 1 violation(s):",
		},
		{
			name: "error case",
			result: Result{
				File:  "test.xml",
				Error: "file not found",
			},
			wantStderr: true,
			wantOutput: "Error: file not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Capture stdout and stderr
			oldStdout := os.Stdout
			oldStderr := os.Stderr
			rOut, wOut, _ := os.Pipe()
			rErr, wErr, _ := os.Pipe()
			os.Stdout = wOut
			os.Stderr = wErr

			outputText(tt.result, false)

			_ = wOut.Close()
			_ = wErr.Close()
			os.Stdout = oldStdout
			os.Stderr = oldStderr

			var bufOut, bufErr strings.Builder
			_, _ = io.Copy(&bufOut, rOut)
			_, _ = io.Copy(&bufErr, rErr)

			output := bufOut.String()
			errOutput := bufErr.String()

			if tt.wantStderr {
				if !strings.Contains(errOutput, tt.wantOutput) {
					t.Errorf("outputText() stderr = %q, want to contain %q", errOutput, tt.wantOutput)
				}
			} else {
				if !strings.Contains(output, tt.wantOutput) {
					t.Errorf("outputText() stdout = %q, want to contain %q", output, tt.wantOutput)
				}
			}
		})
	}
}

func TestRunValidate(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantExit int
	}{
		{
			name:     "no arguments",
			args:     []string{},
			wantExit: exitError,
		},
		{
			name:     "non-existent file",
			args:     []string{"non-existent.xml"},
			wantExit: exitError,
		},
		{
			name:     "invalid format option",
			args:     []string{"--format", "xml", "test.xml"},
			wantExit: exitError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Capture stderr to suppress output during tests
			oldStderr := os.Stderr
			_, w, _ := os.Pipe()
			os.Stderr = w

			exitCode := runValidate(tt.args)

			_ = w.Close()
			os.Stderr = oldStderr

			if exitCode != tt.wantExit {
				t.Errorf("runValidate() exit code = %v, want %v", exitCode, tt.wantExit)
			}
		})
	}
}

func TestIntegration_ValidFile(t *testing.T) {
	// Test with the actual test case file if it exists
	testFile := filepath.Join("..", "..", "testdata", "cii", "en16931", "zugferd_2p0_EN16931_1_Teilrechnung.xml")
	if _, err := os.Stat(testFile); os.IsNotExist(err) {
		t.Skip("Test file not found, skipping integration test")
	}

	result := validateInvoice(testFile)

	// Should not have a fatal error
	if result.Error != "" {
		t.Errorf("Integration test failed with error: %v", result.Error)
	}

	// Should have invoice metadata
	if result.Invoice == nil {
		t.Error("Integration test: invoice metadata is nil")
	} else {
		if result.Invoice.Number == "" {
			t.Error("Integration test: invoice number is empty")
		}
		if result.Invoice.Total == "" {
			t.Error("Integration test: invoice total is empty")
		}
	}

	// Log the result for manual inspection
	t.Logf("Invoice %s validation result: valid=%v, violations=%d",
		result.Invoice.Number, result.Valid, len(result.Violations))
	if len(result.Violations) > 0 {
		t.Logf("Violations found:")
		for _, v := range result.Violations {
			t.Logf("  - %+v", v)
		}
	}
}

func TestIntegration_ValidateCommand(t *testing.T) {
	// Test with the actual test case file if it exists
	testFile := filepath.Join("..", "..", "testdata", "cii", "en16931", "zugferd_2p0_EN16931_1_Teilrechnung.xml")
	if _, err := os.Stat(testFile); os.IsNotExist(err) {
		t.Skip("Test file not found, skipping integration test")
	}

	tests := []struct {
		name     string
		args     []string
		wantExit int
	}{
		{
			name:     "validate with text output",
			args:     []string{testFile},
			wantExit: exitOK, // File is valid after fixing BR-CO-05/06/07/08
		},
		{
			name:     "validate with json output",
			args:     []string{"--format", "json", testFile},
			wantExit: exitOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Capture stdout and stderr to suppress output during tests
			oldStdout := os.Stdout
			oldStderr := os.Stderr
			_, wOut, _ := os.Pipe()
			_, wErr, _ := os.Pipe()
			os.Stdout = wOut
			os.Stderr = wErr

			exitCode := runValidate(tt.args)

			_ = wOut.Close()
			_ = wErr.Close()
			os.Stdout = oldStdout
			os.Stderr = oldStderr

			if exitCode != tt.wantExit {
				t.Errorf("runValidate() exit code = %v, want %v", exitCode, tt.wantExit)
			}
		})
	}
}

// TestValidateInvoice_Warnings checks that warnings are reported although
// they do not make the invoice invalid (issue #128). Line 1 states a net
// amount of 9.17, but 0.083 × 110.00 = 9.13.
func TestValidateInvoice_Warnings(t *testing.T) {
	result := validateInvoice("testdata/line_amount_mismatch.xml")
	if result.Error != "" {
		t.Fatalf("validateInvoice() unexpected error: %v", result.Error)
	}
	if !result.Valid {
		t.Errorf("validateInvoice() valid = false, violations: %v", result.Violations)
	}
	if len(result.Warnings) != 1 {
		t.Fatalf("validateInvoice() warnings = %v, want exactly one", result.Warnings)
	}
	w := result.Warnings[0]
	if w.Rule != "BR-USER-05" {
		t.Errorf("warning rule = %q, want BR-USER-05", w.Rule)
	}
	if !strings.Contains(w.Text, "9.17") || !strings.Contains(w.Text, "9.13") {
		t.Errorf("warning text = %q, want stated 9.17 and calculated 9.13", w.Text)
	}
}

func TestOutputText_Warnings(t *testing.T) {
	tests := []struct {
		name   string
		result Result
		want   []string
	}{
		{
			name: "valid invoice with warning",
			result: Result{
				Checked:  true,
				Valid:    true,
				Invoice:  &InvoiceRef{Number: "INV-003"},
				Warnings: []Violation{{Rule: "BR-USER-05", Fields: []string{"BT-131"}, Text: "line mismatch"}},
			},
			want: []string{
				"✓ Invoice INV-003 is valid",
				"⚠ 1 warning(s):",
				"  - BR-USER-05 (BT-131): line mismatch",
			},
		},
		{
			name: "invalid invoice with warning",
			result: Result{
				Checked:    true,
				Invoice:    &InvoiceRef{Number: "INV-004"},
				Violations: []Violation{{Rule: "BR-1", Text: "violation"}},
				Warnings:   []Violation{{Rule: "BR-USER-05", Text: "line mismatch"}},
			},
			want: []string{
				"✗ Invoice INV-004 has 1 violation(s):",
				"  - BR-1: violation",
				"⚠ 1 warning(s):",
				"  - BR-USER-05: line mismatch",
			},
		},
		{
			name:   "not checked, BT-24 missing",
			result: Result{Invoice: &InvoiceRef{Number: "INV-005"}},
			want:   []string{"? Invoice INV-005 was not checked: the specification identifier (BT-24) is missing"},
		},
		{
			name: "not checked, violations in the PDF",
			result: Result{
				Invoice:    &InvoiceRef{Number: "INV-006", Specification: "urn:example:other"},
				Violations: []Violation{{Rule: "BR-HYBRID-12", Text: "violation"}},
			},
			want: []string{
				"✗ Invoice INV-006 has 1 violation(s):",
				"  - BR-HYBRID-12: violation",
				`? The invoice data was not checked: unknown specification identifier (BT-24) "urn:example:other"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldStdout := os.Stdout
			r, w, _ := os.Pipe()
			os.Stdout = w

			outputText(tt.result, false)

			_ = w.Close()
			os.Stdout = oldStdout

			var buf strings.Builder
			_, _ = io.Copy(&buf, r)
			got := buf.String()

			want := strings.Join(tt.want, "\n") + "\n"
			if got != want {
				t.Errorf("outputText() = %q, want %q", got, want)
			}
		})
	}
}

// TestRunValidate_NotChecked checks that an invoice with violations is not
// reported as valid if BT-24 is missing or unknown (issue #230).
func TestRunValidate_NotChecked(t *testing.T) {
	data, err := os.ReadFile("../../testdata/cii/en16931/zugferd-en16931-einfach.xml")
	if err != nil {
		t.Fatal(err)
	}
	const bt24 = "<ram:ID>urn:cen.eu:en16931:2017</ram:ID>"
	invalid := strings.Replace(string(data), "<ram:DuePayableAmount>529.87", "<ram:DuePayableAmount>500.00", 1)
	if !strings.Contains(invalid, bt24) || invalid == string(data) {
		t.Fatal("test data has changed")
	}

	for _, tt := range []struct {
		name, id    string
		wantChecked bool
		wantExit    int
	}{
		{"known", bt24, true, exitViolations},
		{"unknown", "<ram:ID>urn:example:other</ram:ID>", false, exitNotChecked},
		{"missing", "", false, exitNotChecked},
	} {
		t.Run(tt.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "invoice.xml")
			if err := os.WriteFile(filename, []byte(strings.Replace(invalid, bt24, tt.id, 1)), 0o600); err != nil {
				t.Fatal(err)
			}

			oldStdout := os.Stdout
			r, w, _ := os.Pipe()
			os.Stdout = w
			exitCode := runValidate([]string{"--format", "json", filename})
			_ = w.Close()
			os.Stdout = oldStdout

			var result Result
			if err := json.NewDecoder(r).Decode(&result); err != nil {
				t.Fatal(err)
			}
			if exitCode != tt.wantExit {
				t.Errorf("exit code = %d, want %d", exitCode, tt.wantExit)
			}
			if result.Checked != tt.wantChecked {
				t.Errorf("checked = %t, want %t", result.Checked, tt.wantChecked)
			}
			if result.Valid {
				t.Error("valid = true, want false")
			}
		})
	}
}
