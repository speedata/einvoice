package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/speedata/einvoice"
)

// xmpPacket returns an XMP packet with a PDF/A identification, a PDF/A
// extension schema for ns with the given prefix and the hybrid properties
// (DocumentType, DocumentFileName, Version, ConformanceLevel) in ns.
func xmpPacket(ns, prefix, docType, fileName, version, level string) string {
	return `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
  <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
    <rdf:Description xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/" rdf:about="">
      <pdfaid:part>3</pdfaid:part>
      <pdfaid:conformance>B</pdfaid:conformance>
    </rdf:Description>
    <rdf:Description xmlns:pdfaExtension="http://www.aiim.org/pdfa/ns/extension/" xmlns:pdfaSchema="http://www.aiim.org/pdfa/ns/schema#" xmlns:pdfaProperty="http://www.aiim.org/pdfa/ns/property#" rdf:about="">
      <pdfaExtension:schemas>
        <rdf:Bag>
          <rdf:li rdf:parseType="Resource">
            <pdfaSchema:schema>Factur-X PDFA Extension Schema</pdfaSchema:schema>
            <pdfaSchema:namespaceURI>` + ns + `</pdfaSchema:namespaceURI>
            <pdfaSchema:prefix>` + prefix + `</pdfaSchema:prefix>
            <pdfaSchema:property>
              <rdf:Seq>
                <rdf:li rdf:parseType="Resource">
                  <pdfaProperty:name>DocumentFileName</pdfaProperty:name>
                  <pdfaProperty:valueType>Text</pdfaProperty:valueType>
                  <pdfaProperty:category>external</pdfaProperty:category>
                  <pdfaProperty:description>The name of the embedded XML document</pdfaProperty:description>
                </rdf:li>
              </rdf:Seq>
            </pdfaSchema:property>
          </rdf:li>
        </rdf:Bag>
      </pdfaExtension:schemas>
    </rdf:Description>
    <rdf:Description xmlns:` + prefix + `="` + ns + `" rdf:about="">
      <` + prefix + `:DocumentType>` + docType + `</` + prefix + `:DocumentType>
      <` + prefix + `:DocumentFileName>` + fileName + `</` + prefix + `:DocumentFileName>
      <` + prefix + `:Version>` + version + `</` + prefix + `:Version>
      <` + prefix + `:ConformanceLevel>` + level + `</` + prefix + `:ConformanceLevel>
    </rdf:Description>
  </rdf:RDF>
</x:xmpmeta>
<?xpacket end="w"?>`
}

// validFacturXXMP is the XMP of a correct Factur-X EN 16931 PDF.
var validFacturXXMP = xmpPacket(nsFacturX, "fx", "INVOICE", "factur-x.xml", "1.0", "EN 16931")

// testInvoice returns an invoice with the given profile between a seller
// and a buyer in the given countries.
func testInvoice(spec einvoice.SpecificationID, sellerCountry, buyerCountry string) *einvoice.Invoice {
	inv := &einvoice.Invoice{GuidelineSpecifiedDocumentContextParameter: spec}
	inv.Seller.PostalAddress = &einvoice.PostalAddress{CountryID: sellerCountry}
	inv.Buyer.PostalAddress = &einvoice.PostalAddress{CountryID: buyerCountry}
	return inv
}

// validHybrid returns the embedding of a correct Factur-X EN 16931 PDF.
func validHybrid() *hybridPDF {
	return &hybridPDF{
		FileName:       "factur-x.xml",
		AFRelationship: "Alternative",
		InCatalogAF:    true,
		XMP:            []byte(validFacturXXMP),
	}
}

func ruleCodes(violations []Violation) []string {
	codes := make([]string, len(violations))
	for i, v := range violations {
		codes[i] = v.Rule
	}
	return codes
}

func TestCheckHybridPDF(t *testing.T) {
	tests := []struct {
		name           string
		modify         func(h *hybridPDF, inv *einvoice.Invoice)
		wantViolations []string
		wantWarnings   []string
	}{
		{
			name:   "valid Factur-X",
			modify: func(*hybridPDF, *einvoice.Invoice) {},
		},
		{
			// The case from a Valitool report: the PDF carries ZUGFeRD 1.0
			// metadata, the embedded XML is Factur-X / ZUGFeRD 2.x.
			name: "ZUGFeRD 1.0 metadata",
			modify: func(h *hybridPDF, _ *einvoice.Invoice) {
				h.XMP = []byte(xmpPacket(nsZUGFeRD10, "zf", "INVOICE", "ZUGFeRD-invoice.xml", "1.0", "COMFORT"))
			},
			wantViolations: []string{"BR-HYBRID-04", "BR-HYBRID-07", "BR-HYBRID-08"},
			wantWarnings:   []string{"BR-HYBRID-14"},
		},
		{
			name: "conformance level does not match the profile",
			modify: func(h *hybridPDF, _ *einvoice.Invoice) {
				h.XMP = []byte(xmpPacket(nsFacturX, "fx", "INVOICE", "factur-x.xml", "1.0", "EXTENDED"))
			},
			wantWarnings: []string{"BR-HYBRID-15"},
		},
		{
			name: "properties as attributes",
			modify: func(h *hybridPDF, _ *einvoice.Invoice) {
				h.XMP = []byte(strings.Replace(validFacturXXMP,
					`<rdf:Description xmlns:fx="`+nsFacturX+`" rdf:about="">
      <fx:DocumentType>INVOICE</fx:DocumentType>
      <fx:DocumentFileName>factur-x.xml</fx:DocumentFileName>
      <fx:Version>1.0</fx:Version>
      <fx:ConformanceLevel>EN 16931</fx:ConformanceLevel>
    </rdf:Description>`,
					`<rdf:Description xmlns:fx="`+nsFacturX+`" rdf:about="" fx:DocumentType="INVOICE"
      fx:DocumentFileName="factur-x.xml" fx:Version="1.0" fx:ConformanceLevel="BASIC"/>`, 1))
			},
			wantWarnings: []string{"BR-HYBRID-15"},
		},
		{
			name: "ZUGFeRD 2.0 metadata",
			modify: func(h *hybridPDF, _ *einvoice.Invoice) {
				h.FileName = "zugferd-invoice.xml"
				h.XMP = []byte(xmpPacket(nsZUGFeRD20, "zf", "INVOICE", "zugferd-invoice.xml", "2p0", "EN 16931"))
			},
			wantWarnings: []string{"BR-HYBRID-10"},
		},
		{
			name: "wrong prefix, document type and version",
			modify: func(h *hybridPDF, _ *einvoice.Invoice) {
				h.XMP = []byte(xmpPacket(nsFacturX, "fy", "ORDER", "factur-x.xml", "2.0", "EN 16931"))
			},
			wantViolations: []string{"BR-HYBRID-05", "BR-HYBRID-06", "BR-HYBRID-09"},
		},
		{
			name: "XRechnung",
			modify: func(h *hybridPDF, inv *einvoice.Invoice) {
				inv.GuidelineSpecifiedDocumentContextParameter = einvoice.SpecXRechnung30
				h.FileName = "xrechnung.xml"
				h.XMP = []byte(xmpPacket(nsFacturX, "fx", "INVOICE", "xrechnung.xml", "3.0", "XRECHNUNG"))
			},
		},
		{
			name: "XRechnung level with factur-x.xml",
			modify: func(h *hybridPDF, inv *einvoice.Invoice) {
				inv.GuidelineSpecifiedDocumentContextParameter = einvoice.SpecXRechnung30
				h.XMP = []byte(xmpPacket(nsFacturX, "fx", "INVOICE", "factur-x.xml", "3.0", "XRECHNUNG"))
			},
			wantViolations: []string{"BR-HYBRID-08"},
		},
		{
			name: "no XMP metadata",
			modify: func(h *hybridPDF, _ *einvoice.Invoice) {
				h.XMP = nil
			},
			wantViolations: []string{"BR-HYBRID-03"},
		},
		{
			name: "no Factur-X properties and not PDF/A-3",
			modify: func(h *hybridPDF, _ *einvoice.Invoice) {
				h.XMP = []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/" rdf:about="" pdfaid:part="1" pdfaid:conformance="B"/>
</rdf:RDF></x:xmpmeta>`)
			},
			wantViolations: []string{"BR-HYBRID-02", "BR-HYBRID-03"},
		},
		{
			name: "embedding",
			modify: func(h *hybridPDF, _ *einvoice.Invoice) {
				h.FileName = "invoice.xml"
				h.InCatalogAF = false
				h.AFRelationship = ""
			},
			wantViolations: []string{"BR-HYBRID-12", "BR-HYBRID-13"},
			wantWarnings:   []string{"BR-HYBRID-14", "BR-HYBRID-11"},
		},
		{
			name: "Source is allowed outside Germany",
			modify: func(h *hybridPDF, inv *einvoice.Invoice) {
				inv.Seller.PostalAddress.CountryID = "FR"
				h.AFRelationship = "Source"
			},
		},
		{
			name: "Source is not allowed in Germany",
			modify: func(h *hybridPDF, _ *einvoice.Invoice) {
				h.AFRelationship = "Source"
			},
			wantWarnings: []string{"BR-HYBRID-11"},
		},
		{
			name: "BASIC WL between German parties",
			modify: func(h *hybridPDF, inv *einvoice.Invoice) {
				inv.GuidelineSpecifiedDocumentContextParameter = einvoice.SpecFacturXBasicWL
				h.AFRelationship = "Data"
				h.XMP = []byte(xmpPacket(nsFacturX, "fx", "INVOICE", "factur-x.xml", "1.0", "BASIC WL"))
			},
			wantViolations: []string{"BR-HYBRID-DE-02"},
		},
		{
			name: "MINIMUM between German parties",
			modify: func(h *hybridPDF, inv *einvoice.Invoice) {
				inv.GuidelineSpecifiedDocumentContextParameter = einvoice.SpecFacturXMinimum
				h.AFRelationship = "Data"
				h.XMP = []byte(xmpPacket(nsFacturX, "fx", "INVOICE", "factur-x.xml", "1.0", "MINIMUM"))
			},
			wantViolations: []string{"BR-HYBRID-DE-01"},
		},
		{
			name: "MINIMUM to a buyer in another country",
			modify: func(h *hybridPDF, inv *einvoice.Invoice) {
				inv.GuidelineSpecifiedDocumentContextParameter = einvoice.SpecFacturXMinimum
				inv.Buyer.PostalAddress.CountryID = "AT"
				h.AFRelationship = "Data"
				h.XMP = []byte(xmpPacket(nsFacturX, "fx", "INVOICE", "factur-x.xml", "1.0", "MINIMUM"))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := validHybrid()
			inv := testInvoice(einvoice.SpecEN16931, "DE", "DE")
			tt.modify(h, inv)

			violations, warnings := checkHybridPDF(h, inv)
			if got := ruleCodes(violations); !slices.Equal(got, tt.wantViolations) {
				t.Errorf("violations = %v, want %v\n%v", got, tt.wantViolations, violations)
			}
			if got := ruleCodes(warnings); !slices.Equal(got, tt.wantWarnings) {
				t.Errorf("warnings = %v, want %v\n%v", got, tt.wantWarnings, warnings)
			}
		})
	}
}

func TestCheckHybridPDF_Messages(t *testing.T) {
	h := validHybrid()
	h.XMP = []byte(xmpPacket(nsZUGFeRD10, "zf", "INVOICE", "factur-x.xml", "1.0", "COMFORT"))
	violations, _ := checkHybridPDF(h, testInvoice(einvoice.SpecEN16931, "DE", "DE"))

	var texts []string
	for _, v := range violations {
		texts = append(texts, v.Text)
	}
	all := strings.Join(texts, "\n")
	for _, want := range []string{
		`ZUGFeRD 1.0 namespace "` + nsZUGFeRD10 + `"`,
		`fx:ConformanceLevel is "COMFORT"`,
		`the embedded XML uses the profile EN 16931`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("messages do not contain %q:\n%s", want, all)
		}
	}
}

// TestValidateInvoice_HybridPDF runs the whole validate path on a PDF with
// outdated ZUGFeRD 1.0 metadata around a ZUGFeRD 2.x invoice.
func TestValidateInvoice_HybridPDF(t *testing.T) {
	xml, err := os.ReadFile("../../testdata/cii/en16931/zugferd_2p0_EN16931_1_Teilrechnung.xml")
	if err != nil {
		t.Fatal(err)
	}
	write := func(t *testing.T, xmp string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "invoice.pdf")
		pdf := buildPDF(testPDF{
			files:      []embeddedFile{{name: "factur-x.xml", content: string(xml), afRelationship: "Alternative"}},
			associated: true,
			xmp:        xmp,
		})
		if err := os.WriteFile(path, pdf, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	t.Run("valid metadata", func(t *testing.T) {
		result := validateInvoice(write(t, validFacturXXMP))
		if result.Error != "" {
			t.Fatalf("unexpected error: %s", result.Error)
		}
		for _, v := range append(result.Violations, result.Warnings...) {
			if strings.HasPrefix(v.Rule, "BR-HYBRID") {
				t.Errorf("unexpected finding %s: %s", v.Rule, v.Text)
			}
		}
	})

	t.Run("ZUGFeRD 1.0 metadata", func(t *testing.T) {
		result := validateInvoice(write(t, xmpPacket(nsZUGFeRD10, "zf", "INVOICE", "factur-x.xml", "1.0", "COMFORT")))
		if result.Error != "" {
			t.Fatalf("unexpected error: %s", result.Error)
		}
		if result.Valid {
			t.Error("Valid = true, want false")
		}
		codes := ruleCodes(result.Violations)
		for _, want := range []string{"BR-HYBRID-04", "BR-HYBRID-07"} {
			if !slices.Contains(codes, want) {
				t.Errorf("violations %v do not contain %s", codes, want)
			}
		}
	})
}

func TestReadHybridPDF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invoice.pdf")
	pdf := buildPDF(testPDF{
		files: []embeddedFile{
			{name: "logo.png", content: "PNG"},
			{name: "factur-x.xml", content: "<x/>", afRelationship: "Alternative"},
		},
		associated: true,
		xmp:        validFacturXXMP,
	})
	if err := os.WriteFile(path, pdf, 0o644); err != nil {
		t.Fatal(err)
	}

	h, err := readHybridPDF(path)
	if err != nil {
		t.Fatal(err)
	}
	if h.FileName != "factur-x.xml" || string(h.XML) != "<x/>" {
		t.Errorf("FileName, XML = %q, %q", h.FileName, h.XML)
	}
	if h.AFRelationship != "Alternative" {
		t.Errorf("AFRelationship = %q, want Alternative", h.AFRelationship)
	}
	if !h.InCatalogAF {
		t.Error("InCatalogAF = false, want true")
	}
	if string(h.XMP) != validFacturXXMP {
		t.Errorf("XMP = %q", h.XMP)
	}

	// Without /AF array, /AFRelationship and /Metadata
	if err := os.WriteFile(path, buildTestPDF([]embeddedFile{{name: "factur-x.xml", content: "<x/>"}}, false), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err = readHybridPDF(path)
	if err != nil {
		t.Fatal(err)
	}
	if h.AFRelationship != "" || h.InCatalogAF || h.XMP != nil {
		t.Errorf("AFRelationship, InCatalogAF, XMP = %q, %v, %q; want empty", h.AFRelationship, h.InCatalogAF, h.XMP)
	}
}
