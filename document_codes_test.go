package einvoice

import (
	"testing"

	"github.com/speedata/einvoice/pkg/codelists"
)

// TestDocumentTypeConstants checks the BT-3 constants against the
// generated UNTDID 1001 code list.
func TestDocumentTypeConstants(t *testing.T) {
	tests := []struct {
		code CodeDocument
		want string
	}{
		{DocumentSelfBilledCreditNote, "Self billed credit note"},
		{DocumentPartialInvoice, "Partial invoice"},
		{DocumentCommercialInvoice, "Standard Invoice"},
		{DocumentCreditNote, "Credit note"},
		{DocumentDebitNote, "Debit note"},
		{DocumentCorrectedInvoice, "Corrected invoice"},
		{DocumentPrepaymentInvoice, "Prepayment invoice"},
		{DocumentSelfBilledInvoice, "Self-billed invoice"},
		{DocumentInvoiceInformation, "Invoice information for accounting purposes"},
	}
	for _, tt := range tests {
		if got := codelists.DocumentType(tt.code.String()); got != tt.want {
			t.Errorf("code %s: description %q, want %q", tt.code, got, tt.want)
		}
	}
}
