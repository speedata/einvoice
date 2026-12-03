package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/speedata/einvoice"
)

// parseInvoiceFile parses an invoice from an XML file or ZUGFeRD/Factur-X PDF.
// It detects the file type based on the file extension and routes to the
// appropriate parser.
//
// Supported formats:
//   - Plain XML invoice files
//   - ZUGFeRD/Factur-X PDF files with embedded XML
func parseInvoiceFile(filename string) (*einvoice.Invoice, error) {
	inv, _, err := parseInvoiceOrPDF(filename)
	return inv, err
}

// parseInvoiceOrPDF works like parseInvoiceFile and also returns the PDF
// the invoice was embedded in, or nil for an XML file.
func parseInvoiceOrPDF(filename string) (*einvoice.Invoice, *hybridPDF, error) {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".pdf":
		h, err := readHybridPDF(filename)
		if err != nil {
			return nil, nil, err
		}
		inv, err := einvoice.ParseReader(bytes.NewReader(h.XML))
		if err != nil {
			return nil, nil, err
		}
		return inv, h, nil
	case ".xml":
		inv, err := einvoice.ParseXMLFile(filename)
		return inv, nil, err
	default:
		return nil, nil, fmt.Errorf("unsupported file format (expected XML or PDF)")
	}
}
