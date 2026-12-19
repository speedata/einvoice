# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This is a Go library for reading, writing, and verifying electronic invoices (XML) conforming to the EN 16931 standard. It supports both ZUGFeRD/Factur-X Cross Industry Invoice (CII) format and UBL 2.1 format (Invoice and CreditNote).

## Common Commands

### Testing
```bash
# Run all tests
go test

# Run tests in verbose mode
go test -v

# Run a specific test
go test -run TestName

# Run tests with coverage
go test -cover
```

### Linting
```bash
gofmt -s -l .
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
```
staticcheck is run via `go run` on purpose and must not become a `tool`
dependency in `go.mod` (it would add its dependencies to the module graph
of every project using this library). Keep the version in sync with
`.github/workflows/ci.yml`.

### Building
```bash
# This is a library package, not a standalone binary
# To use it in another project:
go get github.com/speedata/einvoice
```

## Architecture

### Core Components

**Data Model (`model.go`)**
- `Invoice`: Main struct containing all invoice data per EN 16931
- `Party`: Represents buyer, seller, payee, ship-to parties
- `InvoiceLine`: Individual line items on the invoice
- `TradeTax`: VAT breakdown per category (BG-23)
- `AllowanceCharge`: Discounts/charges at document or line level

**Profile Detection:**
Profiles are detected automatically via `GuidelineSpecifiedDocumentContextParameter` (BT-24, type `SpecificationID`) URN:
- `urn:factur-x.eu:1p0:minimum` → Minimum profile
- `urn:factur-x.eu:1p0:basicwl` → Basic WL profile
- `urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:basic` → Basic profile
- `urn:cen.eu:en16931:2017` → EN 16931 profile
- `urn:cen.eu:en16931:2017#conformant#urn:factur-x.eu:1p0:extended` → Extended profile
- `urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0` → XRechnung profile
- `urn:cen.eu:en16931:2017#compliant#urn:fdc:peppol.eu:2017:poacc:billing:3.0` → PEPPOL BIS Billing 3.0

Helper methods: `IsMinimum()`, `IsBasicWL()`, `IsBasic()`, `IsEN16931()`, `IsExtended()`, `IsXRechnung()`, `ProfileLevel()` (returns int 0-5)

**Typed identifiers:**
`SpecificationID` (BT-24, constants `Spec*`), `BusinessProcessID` (BT-23, constants `BP*`) and `EASCode` (scheme of BT-34/BT-49, constants `EAS*`) are distinct string types, so mixing them up is a compile error. Parsers and writers convert explicitly at the XML boundary.

**Parsing**
- `ParseXMLFile(filename)`: Reads both CII and UBL XML files
- `ParseReader(io.Reader)`: Parses from any reader
- **CII Parser (`parser.go`)**: ZUGFeRD/Factur-X format
  - Uses XPath-based parsing via `github.com/speedata/cxpath`
  - Date format: YYYYMMDD (20060102)
- **UBL Parser (`parser_ubl.go`)**: UBL 2.1 Invoice and CreditNote
  - Auto-detects Invoice vs CreditNote based on root element
  - Date format: ISO 8601 (2006-01-02)
  - Namespace handling: Direct `cac:` and `cbc:` prefixes (no document prefix concatenation)
- Format auto-detection: Automatically recognizes CII or UBL based on root element
- Parsing does not validate; callers run `Validate()` afterwards

**Calculation (`calculate.go`)**
- `UpdateApplicableTradeTax(exemptReason)`: Recalculates VAT breakdown from line items and document-level allowances/charges per BR-45
- `UpdateTotals()`: Recalculates all monetary totals per business rules:
  - BR-CO-10: LineTotal = sum of line net amounts (BT-106)
  - BR-CO-13: TaxBasisTotal = LineTotal - AllowanceTotal + ChargeTotal (BT-109)
  - BR-CO-15: GrandTotal = TaxBasisTotal + TaxTotal (BT-112)
  - BR-CO-16: DuePayableAmount = GrandTotal - TotalPrepaid + RoundingAmount (BT-115)

**Validation (Organized by domain)**
The validation logic is split across multiple focused files for maintainability. All validation files and functions follow the `validate_*.go` and `validate*()` naming pattern:

- `validation.go`: ValidationError type, `Validate()` method with intelligent auto-detection
- `validate_core.go`: Core business rules (BR-*, BR-CO-*, BR-DEC-*)
  - `validateCore()`: BR-1 through BR-65
  - `validateCalculations()`: BR-CO-* calculation rules
  - `validateDecimals()`: BR-DEC-* decimal precision rules
- `validate_vat_standard.go`: Standard rated VAT validations (BR-S-1 to BR-S-10)
- `validate_vat_reverse.go`: Reverse charge VAT validations (BR-AE-1 to BR-AE-10)
- `validate_vat_exempt.go`: Exempt from VAT validations (BR-E-1 to BR-E-10)
- `validate_vat_zero.go`: Zero rated VAT validations (BR-Z-1 to BR-Z-10)
- `validate_vat_export.go`: Export outside EU validations (BR-G-1 to BR-G-10)
- `validate_vat_ic.go`: Intra-community supply validations (BR-IC-1 to BR-IC-12)
- `validate_vat_igic.go`: IGIC (Canary Islands) validations (BR-IG-1 to BR-IG-10)
- `validate_vat_ipsi.go`: IPSI (Ceuta/Melilla) validations (BR-IP-1 to BR-IP-10)
- `validate_vat_notsubject.go`: Not subject to VAT validations (BR-O-1 to BR-O-14)
- `validate_peppol.go`: PEPPOL BIS Billing 3.0 validations (PEPPOL-EN16931-R*)
- `validate_zugferd.go`: ZUGFeRD requirements for Germany without a schematron rule (ZF-DE-*, warnings)
- `validate_syntax.go`: EN 16931 syntax-binding rules (CII-SR-*/CII-DT-* for CII, UBL-SR-*/UBL-CR-*/UBL-DT-* for UBL) and code list rules (BR-CL-*)
  - The syntax-binding rules forbid XML elements/attributes without an EN 16931 mapping; the code list rules check coded values against the code lists inlined in the schematron. Both run on the XML tree, not the semantic model, so they only apply to parsed invoices
  - Rule tables are generated from the CEN schematron into `rules/cii_syntax.go`, `rules/ubl_syntax.go`, `rules/cii_codes.go` and `rules/ubl_codes.go` (see `rules/generate.go`)
  - The parser stashes the document tree and the rule sets (one per schematron pattern); the first `Validate()` call evaluates the rules lazily and releases the tree
  - Schematron semantics: per rule set, each node is checked only against the first rule whose context matches ("first match wins")
  - Not applied to the Extended profile (only "conformant" to EN 16931, deliberately allows more elements and codes)
  - Requires goxpath >= v1.0.23 (earlier versions mishandled self::, preceding:: and prefixed wildcards, speedata/goxpath#2, #3, #4, and compared nodes with true()/false() by their effective boolean value, speedata/goxpath#14)

Each validation file contains a single method (e.g., `validateVATStandard()`) with comprehensive documentation explaining:
- The tax category purpose and requirements
- All business rules implemented in that file
- Field references (BT-/BG-) per EN 16931 specification

**Validation API:**
- Public: `Invoice.Validate() error` - Intelligent validation with auto-detection
  - Validates EN 16931 core rules; a parsed invoice with missing or unknown BT-24 is not checked (returns nil)
  - Auto-detects PEPPOL based on specification identifier (BT-24)
  - Auto-detects country rules based on seller location (future: DK, IT, NL, NO, SE)
  - Returns `ValidationError` if violations (errors) exist, nil if valid
  - Warnings do NOT cause validation to fail
- Public: `Invoice.CanValidate() bool` - Whether `Validate()` applies any rules (BT-24 known, or built in code)
- Public: `Invoice.Warnings() []SemanticError` - Returns warnings from last Validate() call
- Public: `Invoice.HasWarnings() bool` - Checks if warnings exist
- Private: `Invoice.violations` field - use `Validate()` accessor
- Private: `Invoice.warnings` field - use `Warnings()` accessor
- Not run during parsing; call it explicitly for parsed and for programmatically built invoices

**Warnings vs Errors:**
- Errors ("muss"/"must"): Hard requirement violations that fail validation
- Warnings ("soll"/"should"): Recommendation violations reported but don't fail validation
- Warning infrastructure available for future "soll" rules from various CIUS specifications
- Access warnings via `Invoice.Warnings()` or `ValidationError.Warnings()`

**Auto-Detection:**
The `Validate()` method uses intelligent auto-detection:
- `isPEPPOL()`: Detects PEPPOL BIS Billing 3.0 from URN
- Country helpers: `isDanish()`, `isItalian()`, `isDutch()`, `isNorwegian()`, `isSwedish()`
- There are no separate validation methods per profile; `Validate()` covers all of them

**Business Rules (`rules/` package)**
- 200 rules auto-generated from EN 16931 schematron (v1.3.16)
- Source: [ConnectingEurope/eInvoicing-EN16931](https://github.com/ConnectingEurope/eInvoicing-EN16931)
- Regenerate: `cd rules && go generate`
- Details: [cmd/genrules/README.md](cmd/genrules/README.md)

Package structure:
- `types.go`: Rule, SyntaxRule, SyntaxAssert structs (manual)
- `custom.go`: Custom rules and aliases (manual)
- `en16931.go`: Generated rule constants (auto-generated)
- `cii_syntax.go`, `ubl_syntax.go`: Generated executable syntax-binding rule tables with context/test XPath expressions (auto-generated via `--syntax-pattern` mode of genrules)
- `cii_codes.go`, `ubl_codes.go`: Generated executable code list rule tables (BR-CL-*), same mode, patterns `EN16931-Codes` and `Codesmodel`
- `generate.go`: go:generate directives (manual)

Rule naming: `BR-01` → `rules.BR1`, `BR-S-08` → `rules.BRS8`, `BR-CO-14` → `rules.BRCO14`

**Writing**
- `Invoice.Write(io.Writer)`: Outputs XML in the format specified by `SchemaType` field
- Uses `github.com/beevik/etree` for XML generation
- **CII Writer (`writer_cii.go`)**: ZUGFeRD/Factur-X format
  - Profile-aware: outputs fields based on `ProfileLevel()` method
  - Level constants: `levelMinimum`=1, `levelBasicWL`=2, `levelBasic`=3, `levelEN16931`=4, `levelExtended`=5
  - Helper functions: `formatPercent()`, `addTimeCIIUDT()`, `addTimeCIIQDT()`
  - Date format: YYYYMMDD (20060102)
- **UBL Writer (`writer_ubl.go`)**: UBL 2.1 Invoice and CreditNote
  - Document type detection: InvoiceTypeCode 381 → CreditNote, 380 → Invoice
  - Root element namespaces:
    - Invoice: `urn:oasis:names:specification:ubl:schema:xsd:Invoice-2`
    - CreditNote: `urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2`
  - Common namespaces: `cac:` (CommonAggregateComponents-2), `cbc:` (CommonBasicComponents-2)
  - Helper functions: `addTimeUBL()` (ISO 8601 date formatting)
  - Modular structure: `writeUBLHeader()`, `writeUBLParties()`, `writeUBLAllowanceCharge()`, `writeUBLTaxTotal()`, `writeUBLMonetarySummation()`, `writeUBLPaymentMeans()`, `writeUBLPaymentTerms()`, `writeUBLLines()`
  - Date format: ISO 8601 (2006-01-02)
- Round-trip support: Written XML can be parsed back to verify correctness

### Key Design Patterns

**Profile Hierarchy**
Profiles are ordered by inclusiveness: Extended (5) > EN16931/PEPPOL/XRechnung (4) > Basic (3) > BasicWL (2) > Minimum (1).
- `ProfileLevel()` returns int 0-5 based on URN
- `MeetsProfileLevel(minLevel int)` replaces old enum comparisons
- `is(minLevel int, inv)` writer helper checks profile level
- Higher profiles include all fields from lower profiles
- Single source of truth: `GuidelineSpecifiedDocumentContextParameter` URN (`SpecificationID`)

**Business Rule Validation**
- Rules are named per EN 16931 spec: BR-1, BR-CO-10, BR-S-8, etc.
- `Validate()` returns `ValidationError` containing violations, or nil if valid
- Warnings don't cause `Validate()` to return an error
- Parsing succeeds even with violations (allows partial data recovery)
- Access violations via `ValidationError.Violations()`
- Access warnings via `Invoice.Warnings()` or `ValidationError.Warnings()`

**Severity Levels (`rules/types.go`):**
- `SeverityError`: Hard requirement violation ("muss"/"must") - fails validation
- `SeverityWarning`: Recommendation violation ("soll"/"should") - reported but passes
- `SeverityInfo`: Reserved for future use

**Decimal Precision**
All monetary amounts use `github.com/shopspring/decimal` for exact arithmetic. Tax calculations round to 2 decimal places. VAT percentage formatting removes trailing zeros via regex.

**XML Namespaces**
- **CII (ZUGFeRD/Factur-X)**:
  - `rsm`: CrossIndustryInvoice:100
  - `ram`: ReusableAggregateBusinessInformationEntity:100
  - `udt`: UnqualifiedDataType:100
  - `qdt`: QualifiedDataType:100
- **UBL 2.1**:
  - Invoice root: `urn:oasis:names:specification:ubl:schema:xsd:Invoice-2`
  - CreditNote root: `urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2`
  - `cac`: CommonAggregateComponents-2
  - `cbc`: CommonBasicComponents-2

### BT/BG Field References

The codebase uses EN 16931 Business Term (BT-) and Business Group (BG-) notation extensively:
- BT-1: Invoice number
- BT-106: Sum of invoice line net amounts
- BT-110: Invoice total VAT amount
- BG-23: VAT breakdown
- BG-25: Invoice line

Comments in code reference these terms. When modifying calculations or validation, preserve these references for traceability to the specification.

### Common Pitfalls

**Calculation Dependencies**
Always call `UpdateApplicableTradeTax()` before `UpdateTotals()` when modifying invoice data. TradeTaxes must be current before total calculations.

**Time Parsing**
Dates use different formats depending on schema type:
- CII (ZUGFeRD/Factur-X): "20060102" (YYYYMMDD)
- UBL 2.1: "2006-01-02" (ISO 8601 YYYY-MM-DD)
Zero time values are treated as "not set" rather than errors.

**ChargeIndicator Boolean**
In `AllowanceCharge`, `ChargeIndicator=false` means allowance/discount, `true` means charge. This affects sign in calculations.
