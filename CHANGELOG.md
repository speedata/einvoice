# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Until 1.0 there is no compatibility promise. From 0.1.0 on, patch
releases (0.1.x) contain no breaking changes; breaking changes increase
the minor version. They are marked with **Breaking** and come with a
migration hint.

Releases up to v0.0.20 are described in the
[GitHub releases](https://github.com/speedata/einvoice/releases).

## [Unreleased]

### Fixed

- `UpdateApplicableTradeTax` keeps the VAT exemption reason text (BT-120)
  and its code (BT-121) of an existing VAT breakdown. Before, the code was
  always lost, and the text as well unless it was passed in. A text passed
  in that differs from the existing one replaces both.

## [0.1.3] - 2026-12-19

### Added

- `Invoice.CanValidate` reports whether `Validate` applies the business
  rules. For a parsed invoice with a missing or unknown specification
  identifier (BT-24), `Validate` returns nil without checking anything
  (#230).
- Warning ZF-DE-1 if a ZUGFeRD invoice (Basic WL to Extended) of a German
  seller has neither a delivery date (BT-72) nor an invoicing period
  (BG-14). Prepayment invoices (386) are exempt (#223).

### Fixed

- `einvoice validate` no longer reports invoices as valid that were not
  checked because BT-24 is missing or unknown. The exit code is now 3
  instead of 0, and the JSON output has `"checked": false` and
  `"valid": false` (#230).

## [0.1.2] - 2026-12-18

### Fixed

- The CII parser reads the rounding amount (BT-114). Before, valid
  invoices with a rounding amount got a BR-CO-16 violation and the value
  was lost when writing the invoice again (#226).
- The invoice line Buyer accounting reference (BT-133) is read from and
  written to CII (#226).
- The value added tax point date (BT-7) and its code (BT-8) are read and
  written in CII and UBL, so BR-CO-3 also works for parsed invoices.
  `TradeTax.DueDateTypeCode` always has the code from UNTDID 2475 (5, 29,
  72); for UBL it is converted from and to UNTDID 2005 (3, 35, 432)
  (#226).
- `UpdateApplicableTradeTax` keeps the tax point date (BT-7) and its code
  (BT-8) instead of dropping them.
- No BR-CO-19 violation for a UBL `cac:InvoicePeriod` that only contains
  the code for BT-8.

## [0.1.1] - 2026-12-03

### Added

- `einvoice validate` checks how the XML is embedded in a
  ZUGFeRD/Factur-X PDF (BR-HYBRID-02 to -15, BR-HYBRID-DE-01/-02 of
  Factur-X 1.07.2 / ZUGFeRD 2.3.2): XMP metadata, name of the embedded
  file, `/AFRelationship` and the catalog's `/AF` array. A PDF with
  outdated ZUGFeRD 1.0 metadata around a ZUGFeRD 2.x invoice, or with an
  `fx:ConformanceLevel` that does not match the profile, now fails or
  gets a warning.

### Fixed

- `cmd/einvoice` picks the fallback XML attachment of a PDF (no known
  invoice file name) in document order instead of at random.

## [0.1.0] - 2026-12-02

This release consolidates the API towards 1.0 and contains breaking
changes; see the entries marked **Breaking** for migration hints.

### Added

- Typed identifiers `SpecificationID` (BT-24), `BusinessProcessID`
  (BT-23) and `EASCode` (scheme of BT-34/BT-49) (#206).
- Constants for frequently used document type codes (BT-3), such as
  `DocumentCommercialInvoice` and `DocumentCreditNote` (#214).
- More PEPPOL BIS Billing 3.0 rules checked on the model: R005, R006,
  R040–R042, R061, R080, R101, R110, R111, P0100, P0104–P0112 (#203).
- The CII parser and writer keep TypeCode and ReferenceTypeCode of the
  line document reference (BT-128) (#203).
- `einvoice validate` shows warnings in text and JSON output (#205).
- `einvoice version` prints the version. GitHub releases contain
  binaries for Linux, macOS (signed and notarized) and Windows.
- Package documentation with an overview and runnable examples for
  reading, validating, building and converting invoices (#212).
- Validation of the EN 16931 code lists (BR-CL-01 to BR-CL-26) on the
  XML tree of parsed invoices, generated from the CEN schematron. Not
  applied to the Extended profile (#208).

### Changed

- **Breaking:** `Invoice.GuidelineSpecifiedDocumentContextParameter`
  is a `SpecificationID`, `Invoice.BPSpecifiedDocumentContextParameter`
  a `BusinessProcessID` and `Party.URIUniversalCommunicationScheme` an
  `EASCode`. The `Spec*`, `BP*` and `EAS*` constants and
  `IsProfileURN`, `ValidateBusinessProcessID`,
  `ValidatePEPPOLSpecificationID` and `ValidateEASCode` use these types
  (#206). String literals can still be assigned; string variables need
  a conversion, e.g. `einvoice.SpecificationID(s)`, and fields passed
  to a function expecting a `string` need `string(...)` or `.String()`.
- **Breaking:** `GetProfileName()` is renamed to `ProfileName()` (#216).
- **Breaking:** `CodePartyType` and its constants (`CUnknownParty`,
  `CSellerParty`, ...) are no longer exported (#216). They were only
  used by the CII writer.
- The UBL writer writes every credit note type code that EN 16931
  allows in `cbc:CreditNoteTypeCode` (81, 83, 261, 262, 296, 308, 381,
  396, 420, 458, 502, 503, 532) as a CreditNote document, not only 381
  (#204).
- PEPPOL-EN16931-R002 allows several notes when seller and buyer are
  German (#203).
- `Note.String()` and `TradeTax.String()` output English text and
  separate the exemption reason (#212).
- go.mod no longer contains golangci-lint as a tool dependency, which
  removes about 200 indirect dependencies from the module graph of
  projects using this library (#207).

### Removed

- **Breaking:** `CodeProfileType`, the `CProfile*` constants and
  `CodeProfileType.ToProfileName()` (#216). Use the BT-24 helpers
  (`ProfileLevel()`, `IsBasic()`, ...) and `ProfileName()` instead.
- **Breaking:** `EAS0183` (#216). Use `EAS0135`.
- **Breaking:** `ErrWrite`, which was never returned (#212).

### Fixed

- `ProfileName()` and `IsProfileURN()` recognize
  `SpecPEPPOLBilling30` (#212).
- The CII writer no longer writes empty elements and empty `schemeID`
  attributes (PEPPOL-EN16931-R008). The CII parser skips empty party
  IDs, global IDs, legal organizations and ship-to parties (#202).
- A preceding invoice reference (BG-3) without issue date (BT-26) is
  written without `FormattedIssueDateTime` instead of `00010101`.
- UBL-SR-30 and UBL-SR-31 are reported for allowances and charges
  respectively; before, allowances were checked as charges
  (goxpath v1.0.23, speedata/goxpath#14).

## [0.0.23] - 2026-10-19

### Added

- BR-DE-19 and BR-DE-20 check the IBAN checksum (ISO 7064 MOD 97-10),
  the country-specific length and reserved check digits.
- BT-124 (external document location) in CII. Supporting documents
  from UBL get the CII type code 916 (#196).
- BT-90 (bank assigned creditor identifier) in UBL (#192).

### Fixed

- The UBL writer produced documents that are invalid against the UBL
  2.1 schema and mapped several business terms to the wrong elements,
  among them BT-9, BT-11, BT-27/28, BT-44/45, BT-82 and BT-89. The UBL
  parser follows the new mapping and still reads documents written by
  earlier versions (#186).
- UBL output follows the cardinalities and element restrictions of the
  EN 16931 UBL syntax binding, also for data from the CII Extended
  profile (#194).
- Deliver-to information (BT-70, BT-71, BG-15) is mapped to the
  correct UBL elements, and the UBL parser reads it at all (#191).
- BR-O-06 and BR-O-07 also report an explicit VAT rate of 0 on
  document level allowances and charges with category O (#193).

## [0.0.22] - 2026-09-14

### Added

- Validation of the EN 16931 syntax-binding rules (CII-SR-*, CII-DT-*,
  UBL-SR-*, UBL-CR-*, UBL-DT-*) on the XML tree of parsed invoices. Not
  applied to the Extended profile. Findings carry an XPath-like
  location in `SemanticError.Location` (#171).

### Changed

- go.mod requires Go 1.26.
- `cmd/einvoice` extracts embedded XML from PDFs with
  speedata/pdfdisassembler instead of pdfcpu, which also handles PDFs
  with an older header version (#164).

### Fixed

- The writers omit the line-level VAT rate (BT-152) for category O,
  and BR-O-05 also reports a rate of 0 in parsed invoices.
- A data race in XPath evaluation when validating from several
  goroutines (goxpath v1.0.19).

## [0.0.21] - 2026-06-17

### Added

- ZUGFeRD 2.5 / Factur-X 1.09 support, including sub invoice lines in
  the Extended profile (`InvoiceLine.ParentLineID`, `LineStatusCode`,
  `LineStatusReasonCode`) and the BR-FXEXT-* rules (#163).
- Warning-level violations: `Invoice.Warnings()`,
  `Invoice.HasWarnings()`, `ValidationError.Warnings()`,
  `ValidationError.WarningCount()`, `ValidationError.HasWarnings()`
  and `rules.Severity` (#131).
- BR-USER-01 to BR-USER-06: non-negative document level allowances
  and charges, line net amount calculation and line subtype (#135).
- PEPPOL-EN16931-R120, R121 and R130 (line calculation) (#129).
- More fields in the output of `einvoice info`.

### Changed

- **Breaking:** EN 16931 rules updated to schematron v1.3.16. The rule
  constants `BR34`, `BR35`, `BR39`, `BR40`, `BR66`, `BRCO25` and
  `BRCO27` are removed together with the rules (#152, #163).
- go.mod requires Go 1.25.

### Fixed

- Element order of the CII writer for the Factur-X 1.09 schemas
  (#163).
- Invoices built in code no longer fail on checks for elements that
  are missing in the XML (BR-12 and others); these checks apply to
  parsed invoices only (#158).
- PDF extraction for ZUGFeRD 2.01 PDFs with header version 1.3 (#142).

[Unreleased]: https://github.com/speedata/einvoice/compare/v0.1.3...HEAD
[0.1.3]: https://github.com/speedata/einvoice/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/speedata/einvoice/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/speedata/einvoice/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/speedata/einvoice/compare/v0.0.23...v0.1.0
[0.0.23]: https://github.com/speedata/einvoice/compare/v0.0.22...v0.0.23
[0.0.22]: https://github.com/speedata/einvoice/compare/v0.0.21...v0.0.22
[0.0.21]: https://github.com/speedata/einvoice/compare/v0.0.20...v0.0.21
