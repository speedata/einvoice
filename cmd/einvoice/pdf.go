package main

import (
	"fmt"
	"strings"

	pdf "github.com/speedata/pdfdisassembler"
)

// knownInvoiceXMLNames lists the embedded XML filenames used by the common
// hybrid invoice standards, in order of preference.
var knownInvoiceXMLNames = []string{
	"factur-x.xml",        // Factur-X / ZUGFeRD 2.x standard
	"ZUGFeRD-invoice.xml", // ZUGFeRD 1.x
	"zugferd-invoice.xml", // ZUGFeRD 2.0
	"xrechnung.xml",       // XRechnung
}

// hybridPDF holds the parts of a ZUGFeRD/Factur-X PDF that are needed to
// parse the invoice and to check how it is embedded (BR-HYBRID-*).
type hybridPDF struct {
	XML            []byte // content of the embedded invoice XML
	FileName       string // its name in the EmbeddedFiles name tree
	AFRelationship string // /AFRelationship of its file specification, "" if absent
	InCatalogAF    bool   // its file specification is listed in the catalog's /AF array
	XMP            []byte // the catalog's /Metadata stream, nil if absent
}

// extractXMLFromPDF extracts the embedded invoice XML from a ZUGFeRD/Factur-X PDF.
func extractXMLFromPDF(filename string) ([]byte, error) {
	h, err := readHybridPDF(filename)
	if err != nil {
		return nil, err
	}
	return h.XML, nil
}

// readHybridPDF reads the embedded invoice XML of a ZUGFeRD/Factur-X PDF,
// together with its file specification and the XMP metadata. It searches for
// commonly-named embedded XML files and takes the first match.
//
// ZUGFeRD/Factur-X PDFs embed the invoice XML as a PDF attachment (PDF/A-3)
// stored in the catalog's EmbeddedFiles name tree. We use the read-only
// pdfdisassembler parser, which walks that name tree directly without the
// strict PDF-version validation that rejects PDF/A-3 features (e.g.
// AFRelationship) on files declaring an older header version.
func readHybridPDF(filename string) (*hybridPDF, error) {
	r, err := pdf.OpenFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to open PDF: %w", err)
	}
	defer func() { _ = r.Close() }()

	// Collect all embedded files from the catalog's EmbeddedFiles name tree.
	files := r.EmbeddedFiles()
	if len(files) == 0 {
		return nil, fmt.Errorf("PDF contains no embedded files (not a ZUGFeRD/Factur-X invoice)")
	}

	attachments := make(map[string]*pdf.Dict, len(files))
	for _, f := range files {
		attachments[f.Name] = f.Spec
	}

	h := &hybridPDF{}
	// First pass: exact matches with known invoice filenames.
	for _, name := range knownInvoiceXMLNames {
		if fileSpec, ok := attachments[name]; ok {
			if data, err := readEmbeddedFile(fileSpec); err == nil {
				h.XML, h.FileName = data, name
				break
			}
		}
	}

	// Second pass: any .xml file as fallback, in document order.
	if h.XML == nil {
		for _, f := range files {
			if strings.HasSuffix(strings.ToLower(f.Name), ".xml") {
				if data, err := readEmbeddedFile(f.Spec); err == nil {
					h.XML, h.FileName = data, f.Name
					break
				}
			}
		}
	}
	if h.XML == nil {
		return nil, fmt.Errorf("PDF contains no invoice XML attachment")
	}

	fileSpec := attachments[h.FileName]
	if rel, ok := fileSpec.Name("AFRelationship"); ok {
		h.AFRelationship = string(rel)
	}
	if cat, err := r.Catalog(); err == nil {
		h.InCatalogAF = listsFileSpec(r, cat, fileSpec)
		if meta, ok := cat.Stream("Metadata"); ok {
			if data, err := meta.Content(); err == nil {
				h.XMP = data
			}
		}
	}
	return h, nil
}

// listsFileSpec reports whether the catalog's /AF array (associated files)
// contains fileSpec. Entries are compared by identity (resolved references
// are cached by the reader) and, for direct dictionaries, by file name.
func listsFileSpec(r *pdf.Reader, cat, fileSpec *pdf.Dict) bool {
	af, ok := cat.Array("AF")
	if !ok {
		return false
	}
	name := fileSpecName(fileSpec)
	for _, entry := range af {
		d, err := r.ResolveDict(entry)
		if err != nil {
			continue
		}
		if d == fileSpec || (name != "" && fileSpecName(d) == name) {
			return true
		}
	}
	return false
}

// fileSpecName returns the file name of a file specification, preferring the
// Unicode name /UF over /F.
func fileSpecName(fileSpec *pdf.Dict) string {
	for _, key := range []string{"UF", "F"} {
		if s, ok := fileSpec.String(key); ok {
			return s
		}
	}
	return ""
}

// readEmbeddedFile returns the decoded content of an embedded file from its
// file specification dictionary. The embedded stream lives in /EF, preferring
// /F (the standard file) over /UF (the Unicode file name variant).
func readEmbeddedFile(fileSpec *pdf.Dict) ([]byte, error) {
	ef, ok := fileSpec.Dict("EF")
	if !ok {
		return nil, fmt.Errorf("file specification has no embedded file stream")
	}
	for _, key := range []string{"F", "UF"} {
		if stream, ok := ef.Stream(key); ok {
			data, err := stream.Content()
			if err != nil {
				return nil, fmt.Errorf("failed to decode embedded file: %w", err)
			}
			return data, nil
		}
	}
	return nil, fmt.Errorf("file specification has no embedded file stream")
}
