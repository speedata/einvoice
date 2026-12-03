package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/beevik/etree"
	"github.com/speedata/einvoice"
)

// This file checks how the invoice XML is embedded in a ZUGFeRD/Factur-X
// PDF: the XMP metadata, the file name and the associated file relation.
// The rules are the BR-HYBRID-* rules of the Factur-X 1.07.2 / ZUGFeRD 2.3.2
// specification ("Business Rules HYBRID") with the code lists HybridDocument,
// HybridConformance, Filename and HybridVersion. Rules without a technical
// check (BR-HYBRID-01, BR-FX-DE-*) and the PDF/A conformance of the PDF
// itself (beyond the declared PDF/A part) are not checked.

// XMP namespaces.
const (
	nsFacturX    = "urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#"
	nsZUGFeRD20  = "urn:zugferd:pdfa:CrossIndustryDocument:invoice:1p0#" // still accepted for backward compatibility
	nsZUGFeRD10  = "urn:ferd:pdfa:CrossIndustryDocument:invoice:1p0#"
	nsPDFAID     = "http://www.aiim.org/pdfa/ns/id/"
	nsPDFASchema = "http://www.aiim.org/pdfa/ns/schema#"
)

// Conformance levels (code list HybridConformance, without COMFORT, which
// only applies to Order-X).
const (
	levelNameMinimum   = "MINIMUM"
	levelNameBasicWL   = "BASIC WL"
	levelNameBasic     = "BASIC"
	levelNameEN16931   = "EN 16931"
	levelNameExtended  = "EXTENDED"
	levelNameXRechnung = "XRECHNUNG"
)

var hybridConformanceLevels = []string{
	levelNameMinimum, levelNameBasicWL, levelNameBasic,
	levelNameEN16931, levelNameExtended, levelNameXRechnung,
}

// hybridVersions is the code list HybridVersion; only 1.0 is current.
var hybridVersions = []string{"1.0", "1p0", "2p0", "2p1", "2p2"}

// hybridRule is a BR-HYBRID-* rule. Rules with warning set are "should"
// rules and do not make the invoice invalid.
type hybridRule struct {
	code        string
	description string
	fields      []string
	warning     bool
}

var (
	brHybrid02   = hybridRule{code: "BR-HYBRID-02", description: "The PDF envelope of a hybrid document must use the PDF/A-3 standard (ISO 19005-3). PDF/A-4f (ISO 19005-4) is allowed as well."}
	brHybrid03   = hybridRule{code: "BR-HYBRID-03", description: "A PDF/A extension schema (XMP) following the structure definition of the specification must be used."}
	brHybrid04   = hybridRule{code: "BR-HYBRID-04", description: "The URI of the extension schema must be urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#."}
	brHybrid05   = hybridRule{code: "BR-HYBRID-05", description: "The schema namespace prefix of the XMP extension schema must be fx."}
	brHybrid06   = hybridRule{code: "BR-HYBRID-06", description: "fx:DocumentType in the XMP instance must be a value of the code list HybridDocumentType (INVOICE for invoices)."}
	brHybrid07   = hybridRule{code: "BR-HYBRID-07", description: "fx:ConformanceLevel in the XMP instance must be a value of the code list HybridConformanceType."}
	brHybrid08   = hybridRule{code: "BR-HYBRID-08", description: "fx:DocumentFileName in the XMP instance must be a value of the code list HybridDocumentFilename (factur-x.xml, or xrechnung.xml for the XRECHNUNG profile)."}
	brHybrid09   = hybridRule{code: "BR-HYBRID-09", description: "fx:Version in the XMP instance must be a value of the code list HybridDocumentVersion."}
	brHybrid10   = hybridRule{code: "BR-HYBRID-10", description: "fx:Version should be 1.0.", warning: true}
	brHybrid11   = hybridRule{code: "BR-HYBRID-11", description: "The relationship (AFRelationship) between the embedded document and the PDF should follow the table in the specification: Data for MINIMUM and BASIC WL, Alternative for the other profiles in Germany, Alternative, Source or Data in France.", warning: true}
	brHybrid12   = hybridRule{code: "BR-HYBRID-12", description: "The XML must be embedded as specified (an associated file of the document, listed in the catalog's /AF array) so it can be extracted easily."}
	brHybrid13   = hybridRule{code: "BR-HYBRID-13", description: "The name of the embedded file must be a value of the code list HybridDocumentFilename."}
	brHybrid14   = hybridRule{code: "BR-HYBRID-14", description: "The name of the embedded file should match fx:DocumentFileName.", warning: true}
	brHybrid15   = hybridRule{code: "BR-HYBRID-15", description: "fx:ConformanceLevel should match the profile of the embedded XML document.", fields: []string{"BT-24"}, warning: true}
	brHybridDE01 = hybridRule{code: "BR-HYBRID-DE-01", description: "If seller and buyer are located in Germany, the MINIMUM profile must not be used.", fields: []string{"BT-24", "BT-40", "BT-55"}}
	brHybridDE02 = hybridRule{code: "BR-HYBRID-DE-02", description: "If seller and buyer are located in Germany, the BASIC WL profile must not be used.", fields: []string{"BT-24", "BT-40", "BT-55"}}
)

// xmpInfo holds the XMP properties the BR-HYBRID-* rules refer to.
type xmpInfo struct {
	PDFAPart string
	// Namespace of the hybrid properties (DocumentType, ...), "" if none were found.
	Namespace        string
	DocumentType     string
	DocumentFileName string
	Version          string
	ConformanceLevel string
	// ExtensionSchemas maps the namespace URI of each PDF/A extension schema
	// to its prefix.
	ExtensionSchemas map[string]string
}

// hybridProperties are the local names of the Factur-X XMP properties.
var hybridProperties = []string{"DocumentType", "DocumentFileName", "Version", "ConformanceLevel"}

// isHybridNamespace reports whether ns looks like a namespace of the
// ZUGFeRD/Factur-X XMP properties, including outdated and misspelled ones,
// so that those can be reported instead of being missed.
func isHybridNamespace(ns string) bool {
	return strings.Contains(strings.ToLower(ns), "crossindustrydocument")
}

// parseXMP extracts the properties needed by the hybrid checks from an XMP
// packet. Properties may be written as elements or as attributes of
// rdf:Description.
func parseXMP(data []byte) (*xmpInfo, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(data); err != nil {
		return nil, err
	}
	info := &xmpInfo{ExtensionSchemas: map[string]string{}}
	props := map[string]map[string]string{} // namespace → local name → value

	visit := func(ns, local, value string) {
		value = strings.TrimSpace(value)
		switch {
		case ns == nsPDFAID && local == "part":
			info.PDFAPart = value
		case isHybridNamespace(ns) && slices.Contains(hybridProperties, local):
			if props[ns] == nil {
				props[ns] = map[string]string{}
			}
			props[ns][local] = value
		}
	}

	var walk func(e *etree.Element)
	walk = func(e *etree.Element) {
		ns := e.NamespaceURI()
		if ns == nsPDFASchema && e.Tag == "namespaceURI" && e.Parent() != nil {
			prefix := ""
			for _, sib := range e.Parent().ChildElements() {
				if sib.Tag == "prefix" && sib.NamespaceURI() == nsPDFASchema {
					prefix = strings.TrimSpace(sib.Text())
				}
			}
			info.ExtensionSchemas[strings.TrimSpace(e.Text())] = prefix
		}
		if len(e.ChildElements()) == 0 {
			visit(ns, e.Tag, e.Text())
		}
		for _, a := range e.Attr {
			if a.Space == "xmlns" || (a.Space == "" && a.Key == "xmlns") {
				continue
			}
			visit(a.NamespaceURI(), a.Key, a.Value)
		}
		for _, c := range e.ChildElements() {
			walk(c)
		}
	}
	walk(doc.Root())

	// Prefer the current namespace, then the ZUGFeRD 2.0 one, then any other
	// (in a stable order) so that outdated metadata gets reported.
	var namespaces []string
	for ns := range props {
		namespaces = append(namespaces, ns)
	}
	sort.Strings(namespaces)
	for _, preferred := range []string{nsZUGFeRD20, nsFacturX} {
		if i := slices.Index(namespaces, preferred); i > 0 {
			namespaces = append([]string{preferred}, slices.Delete(namespaces, i, i+1)...)
		}
	}
	if len(namespaces) > 0 {
		info.Namespace = namespaces[0]
		p := props[info.Namespace]
		info.DocumentType = p["DocumentType"]
		info.DocumentFileName = p["DocumentFileName"]
		info.Version = p["Version"]
		info.ConformanceLevel = p["ConformanceLevel"]
	}
	return info, nil
}

// conformanceLevelOf returns the fx:ConformanceLevel matching the profile
// (BT-24) of the invoice, or "" for a profile without one (e.g. PEPPOL).
func conformanceLevelOf(inv *einvoice.Invoice) string {
	switch {
	case inv.IsMinimum():
		return levelNameMinimum
	case inv.IsBasicWL():
		return levelNameBasicWL
	case inv.IsBasic():
		return levelNameBasic
	case inv.IsEN16931():
		return levelNameEN16931
	case inv.IsExtended():
		return levelNameExtended
	case inv.IsXRechnung():
		return levelNameXRechnung
	}
	return ""
}

// countryOf returns the country code of a party's postal address.
func countryOf(p einvoice.Party) string {
	if p.PostalAddress == nil {
		return ""
	}
	return p.PostalAddress.CountryID
}

// hybridFindings collects the results of the hybrid checks.
type hybridFindings struct {
	violations []Violation
	warnings   []Violation
}

func (f *hybridFindings) add(r hybridRule, location, format string, args ...any) {
	v := Violation{
		Rule:        r.code,
		Description: r.description,
		Text:        fmt.Sprintf(format, args...),
		Location:    location,
		Fields:      r.fields,
	}
	if r.warning {
		f.warnings = append(f.warnings, v)
	} else {
		f.violations = append(f.violations, v)
	}
}

// checkHybridPDF checks the embedding of the invoice XML in a
// ZUGFeRD/Factur-X PDF against the BR-HYBRID-* rules. inv is the invoice
// parsed from h.XML.
func checkHybridPDF(h *hybridPDF, inv *einvoice.Invoice) (violations, warnings []Violation) {
	var f hybridFindings
	xmlLevel := conformanceLevelOf(inv)

	ns := ""
	if h.XMP == nil {
		f.add(brHybrid03, "XMP", "The PDF has no XMP metadata (catalog /Metadata)")
	} else if xmp, err := parseXMP(h.XMP); err != nil {
		f.add(brHybrid03, "XMP", "The XMP metadata cannot be parsed: %v", err)
	} else {
		ns = xmp.Namespace
		checkXMP(&f, h, xmp, xmlLevel)
	}

	// Embedding (BR-HYBRID-11 to -13)
	if !h.InCatalogAF {
		f.add(brHybrid12, "/AF", "The file specification of %q is not listed in the catalog's /AF array", h.FileName)
	}
	if !slices.Contains(allowedFileNames(ns), h.FileName) {
		f.add(brHybrid13, "/EmbeddedFiles", "The invoice XML is embedded as %q, expected %s", h.FileName, quoteList(allowedFileNames(ns)))
	}
	if want := expectedAFRelationships(xmlLevel, countryOf(inv.Seller)); want != nil && !slices.Contains(want, h.AFRelationship) {
		got := "no /AFRelationship"
		if h.AFRelationship != "" {
			got = "/AFRelationship /" + h.AFRelationship
		}
		f.add(brHybrid11, "/AFRelationship", "The file specification of %q has %s, expected %s for profile %s", h.FileName, got, quoteList(want), xmlLevel)
	}

	// Profiles not allowed between German parties (BR-HYBRID-DE-01, -02)
	if countryOf(inv.Seller) == "DE" && countryOf(inv.Buyer) == "DE" {
		switch xmlLevel {
		case levelNameMinimum:
			f.add(brHybridDE01, "", "Seller and buyer are located in Germany, but the invoice uses the MINIMUM profile")
		case levelNameBasicWL:
			f.add(brHybridDE02, "", "Seller and buyer are located in Germany, but the invoice uses the BASIC WL profile")
		}
	}
	return f.violations, f.warnings
}

// checkXMP checks the XMP metadata (BR-HYBRID-02 to -10, -14, -15).
func checkXMP(f *hybridFindings, h *hybridPDF, xmp *xmpInfo, xmlLevel string) {
	switch xmp.PDFAPart {
	case "3", "4":
	case "":
		f.add(brHybrid02, "XMP pdfaid:part", "The XMP metadata declares no PDF/A part (pdfaid:part)")
	default:
		f.add(brHybrid02, "XMP pdfaid:part", "The XMP metadata declares PDF/A-%s, expected PDF/A-3", xmp.PDFAPart)
	}

	if xmp.Namespace == "" {
		f.add(brHybrid03, "XMP", "The XMP metadata contains no Factur-X properties (fx:DocumentType, fx:DocumentFileName, fx:Version, fx:ConformanceLevel)")
		return
	}

	switch xmp.Namespace {
	case nsFacturX, nsZUGFeRD20:
		prefix, ok := xmp.ExtensionSchemas[xmp.Namespace]
		wantPrefix := map[string]string{nsFacturX: "fx", nsZUGFeRD20: "zf"}[xmp.Namespace]
		if ok && prefix != wantPrefix {
			f.add(brHybrid05, "XMP pdfaSchema:prefix", "The extension schema for %q has the prefix %q, expected %q", xmp.Namespace, prefix, wantPrefix)
		}
	case nsZUGFeRD10:
		f.add(brHybrid04, "XMP", "The XMP properties use the ZUGFeRD 1.0 namespace %q, expected %q", xmp.Namespace, nsFacturX)
	default:
		f.add(brHybrid04, "XMP", "The XMP properties use the namespace %q, expected %q", xmp.Namespace, nsFacturX)
	}
	if _, ok := xmp.ExtensionSchemas[xmp.Namespace]; !ok {
		f.add(brHybrid03, "XMP pdfaExtension:schemas", "The XMP metadata has no PDF/A extension schema for the namespace %q", xmp.Namespace)
	}

	if xmp.DocumentType != "INVOICE" {
		f.add(brHybrid06, "XMP fx:DocumentType", "fx:DocumentType is %s, expected \"INVOICE\"", quoteOrMissing(xmp.DocumentType))
	}

	levelValid := slices.Contains(hybridConformanceLevels, xmp.ConformanceLevel)
	if !levelValid {
		hint := ""
		if xmlLevel != "" {
			hint = fmt.Sprintf("; the embedded XML uses the profile %s", xmlLevel)
		}
		f.add(brHybrid07, "XMP fx:ConformanceLevel", "fx:ConformanceLevel is %s, expected one of %s%s", quoteOrMissing(xmp.ConformanceLevel), quoteList(hybridConformanceLevels), hint)
	} else if xmlLevel != "" && xmp.ConformanceLevel != xmlLevel {
		f.add(brHybrid15, "XMP fx:ConformanceLevel", "fx:ConformanceLevel is %q, but the embedded XML uses the profile %s", xmp.ConformanceLevel, xmlLevel)
	}

	switch names := allowedFileNames(xmp.Namespace); {
	case !slices.Contains(names, xmp.DocumentFileName):
		f.add(brHybrid08, "XMP fx:DocumentFileName", "fx:DocumentFileName is %s, expected %s", quoteOrMissing(xmp.DocumentFileName), quoteList(names))
	case xmp.DocumentFileName == "xrechnung.xml" && levelValid && xmp.ConformanceLevel != levelNameXRechnung:
		f.add(brHybrid08, "XMP fx:DocumentFileName", "fx:DocumentFileName is \"xrechnung.xml\", which requires fx:ConformanceLevel XRECHNUNG, not %q", xmp.ConformanceLevel)
	case xmp.DocumentFileName != "xrechnung.xml" && xmp.ConformanceLevel == levelNameXRechnung:
		f.add(brHybrid08, "XMP fx:DocumentFileName", "fx:ConformanceLevel XRECHNUNG requires fx:DocumentFileName \"xrechnung.xml\", not %q", xmp.DocumentFileName)
	}
	if xmp.DocumentFileName != "" && xmp.DocumentFileName != h.FileName {
		f.add(brHybrid14, "XMP fx:DocumentFileName", "The invoice XML is embedded as %q, but fx:DocumentFileName is %q", h.FileName, xmp.DocumentFileName)
	}

	// For the XRECHNUNG profile, fx:Version is the version of the XRechnung
	// specification (Factur-X 1.07.2, section 7.7), e.g. 3.0, so the code
	// list HybridVersion does not apply.
	switch {
	case xmp.ConformanceLevel == levelNameXRechnung:
	case !slices.Contains(hybridVersions, xmp.Version):
		f.add(brHybrid09, "XMP fx:Version", "fx:Version is %s, expected one of %s", quoteOrMissing(xmp.Version), quoteList(hybridVersions))
	case xmp.Version != "1.0":
		f.add(brHybrid10, "XMP fx:Version", "fx:Version is %q, the current version is \"1.0\"", xmp.Version)
	}
}

// allowedFileNames returns the valid names of the embedded invoice XML
// (code list HybridDocumentFilename). With the ZUGFeRD 2.0 namespace, which
// is still accepted, its file name zugferd-invoice.xml is valid as well.
func allowedFileNames(ns string) []string {
	if ns == nsZUGFeRD20 {
		return []string{"factur-x.xml", "xrechnung.xml", "zugferd-invoice.xml"}
	}
	return []string{"factur-x.xml", "xrechnung.xml"}
}

// expectedAFRelationships returns the allowed /AFRelationship values for a
// profile (Factur-X 1.07.2, section 6.2.2). Germany requires Alternative for
// all profiles from BASIC on, France also allows Source and Data. It returns
// nil if the profile has no entry in the table.
func expectedAFRelationships(level, sellerCountry string) []string {
	switch level {
	case levelNameMinimum, levelNameBasicWL:
		return []string{"Data"}
	case levelNameXRechnung:
		return []string{"Alternative"}
	case levelNameBasic, levelNameEN16931, levelNameExtended:
		if sellerCountry == "DE" {
			return []string{"Alternative"}
		}
		return []string{"Alternative", "Source", "Data"}
	}
	return nil
}

func quoteOrMissing(s string) string {
	if s == "" {
		return "missing"
	}
	return fmt.Sprintf("%q", s)
}

func quoteList(values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(quoted, ", ")
}
