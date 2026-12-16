package finance_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/hishumi/backend/internal/finance"
	"github.com/stretchr/testify/require"
)

// TestSellerPayableReferenceTypesAreClassified is the completeness guard for
// the seller earnings read model.
//
// It walks every production Go file below internal/finance, finds functions
// that both touch the seller's SELLER_PAYABLE account and post a ledger
// transaction, and extracts the reference_type argument of that posting.
// Every extracted reference type must be present in the explicit finance
// classification. A new producer that adds an unclassified reference type
// fails this test instead of silently disappearing from lifetime earnings.
//
// LEDGER WRITE SHAPES (S-2 introduced the second one):
//
//  1. Direct:  ledgerRepo.CreateTransaction(ctx, tx, idemKey, refType, ...)
//     — reference_type is argument index 3.
//  2. Choke point: s.postLedger(ctx, tx, op, idemKey, refType, ...)
//     — reference_type is argument index 4. The detector does NOT trust the
//     name: it first proves (from the postLedger declaration in the walked
//     tree) that the referenceType parameter is forwarded unchanged to the
//     CreateTransaction call at index 3. An unprovable indirection is a hard
//     problem, never a silent pass.
func TestSellerPayableReferenceTypesAreClassified(t *testing.T) {
	classified := make(map[string]bool)
	for _, ref := range finance.SellerPayableClassifiedReferenceTypes() {
		classified[ref] = true
	}

	found, problems := collectSellerPayableProducers(".")
	for _, problem := range problems {
		t.Error(problem)
	}

	if len(found) == 0 && len(problems) == 0 {
		t.Fatal("completeness guard found no SELLER_PAYABLE producers; detector is vacuous")
	}

	for ref, path := range found {
		if !classified[ref] {
			t.Errorf("unclassified SELLER_PAYABLE reference_type %q in %s; add it to internal/finance/reference_types.go", ref, path)
		}
	}

	for _, ref := range finance.SellerPayableEarningsCreditReferenceTypes() {
		if _, ok := found[ref]; !ok {
			t.Errorf("earnings credit reference_type %q is classified but no producer was found", ref)
		}
	}
	for _, ref := range finance.SellerPayableEarningsDebitReferenceTypes() {
		if _, ok := found[ref]; !ok {
			t.Errorf("earnings debit reference_type %q is classified but no producer was found", ref)
		}
	}
	for _, ref := range finance.SellerPayableNonEarningsReferenceTypes() {
		if _, ok := found[ref]; !ok {
			t.Errorf("non-earnings reference_type %q is classified but no producer was found", ref)
		}
	}
}

// createTransactionRefArgIndex is the 0-based argument position of
// reference_type in LedgerRepository.CreateTransaction:
// (ctx, tx, idempotencyKey, referenceType, referenceID, orderID, paymentID,
// entries).
const createTransactionRefArgIndex = 3

// postLedgerRefArgIndex is the 0-based argument position of reference_type in
// FinanceService.postLedger:
// (ctx, tx, op, idempotencyKey, referenceType, referenceID, orderID,
// paymentID, entries).
const postLedgerRefArgIndex = 4

// collectSellerPayableProducers scans production Go files under root and
// returns reference_type -> producing file for every SELLER_PAYABLE ledger
// posting, plus hard problems (unparseable files, unprovable indirection,
// non-literal reference types). A problem is never a silent pass.
func collectSellerPayableProducers(root string) (found map[string]string, problems []string) {
	found = make(map[string]string)
	fset := token.NewFileSet()

	type parsedFile struct {
		path string
		file *ast.File
	}
	var files []parsedFile

	walkErr := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		files = append(files, parsedFile{path: path, file: file})
		return nil
	})
	if walkErr != nil {
		return found, []string{"walk finance source: " + walkErr.Error()}
	}

	// Pass 1: prove the postLedger indirection. The wrapper is only trusted
	// when its declaration shows the referenceType parameter forwarded
	// unchanged into the CreateTransaction call.
	postLedgerProven := false
	for _, pf := range files {
		if provesPostLedgerForwarding(pf.file) {
			postLedgerProven = true
			break
		}
	}

	// Pass 2: extract reference types from both ledger-write shapes.
	for _, pf := range files {
		for _, decl := range pf.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if !functionTouchesSellerPayable(fn.Body) {
				continue
			}

			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				name := calledName(call.Fun)
				refArg := -1
				switch name {
				case "CreateTransaction":
					refArg = createTransactionRefArgIndex
				case "postLedger":
					if !postLedgerProven {
						problems = append(problems,
							fset.Position(call.Pos()).String()+": postLedger call in "+fn.Name.Name+" cannot be traced — indirection unproven, classification cannot be established")
						return true
					}
					refArg = postLedgerRefArgIndex
				default:
					return true
				}
				if len(call.Args) <= refArg {
					problems = append(problems,
						fset.Position(call.Pos()).String()+": "+name+" call in "+fn.Name.Name+" has no reference_type argument")
					return true
				}
				lit, ok := call.Args[refArg].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					problems = append(problems,
						fset.Position(call.Pos()).String()+": "+name+" reference_type in "+fn.Name.Name+" is not a string literal; classification cannot be proven")
					return true
				}
				ref, err := strconv.Unquote(lit.Value)
				if err != nil {
					problems = append(problems,
						fset.Position(call.Pos()).String()+": unquote reference_type: "+err.Error())
					return true
				}
				found[ref] = pf.path
				return true
			})
		}
	}
	return found, problems
}

// provesPostLedgerForwarding reports whether file declares a postLedger
// method whose referenceType parameter is forwarded unchanged to a
// CreateTransaction call. This binds the detector to the actual wrapper
// contract instead of trusting a call name that happens to match.
func provesPostLedgerForwarding(file *ast.File) bool {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "postLedger" || fn.Type == nil {
			continue
		}
		if !hasParamNamed(fn.Type, "referenceType") {
			continue
		}
		forwarded := false
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || calledName(call.Fun) != "CreateTransaction" {
				return true
			}
			if len(call.Args) <= createTransactionRefArgIndex {
				return true
			}
			if ident, ok := call.Args[createTransactionRefArgIndex].(*ast.Ident); ok && ident.Name == "referenceType" {
				forwarded = true
				return false
			}
			return true
		})
		if forwarded {
			return true
		}
	}
	return false
}

// hasParamNamed reports whether the function type declares a parameter with
// the given name.
func hasParamNamed(fnType *ast.FuncType, name string) bool {
	if fnType.Params == nil {
		return false
	}
	for _, field := range fnType.Params.List {
		for _, ident := range field.Names {
			if ident.Name == name {
				return true
			}
		}
	}
	return false
}

func functionTouchesSellerPayable(body *ast.BlockStmt) bool {
	touches := false
	ast.Inspect(body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.SelectorExpr:
			if n.Sel.Name == "AccountSellerPayable" {
				touches = true
			}
		case *ast.Ident:
			if n.Name == "sellerPayableID" {
				touches = true
			}
		}
		return true
	})
	return touches
}

func calledName(expr ast.Expr) string {
	switch n := expr.(type) {
	case *ast.Ident:
		return n.Name
	case *ast.SelectorExpr:
		return n.Sel.Name
	default:
		return ""
	}
}

// ---------------------------------------------------------------------------
// Detector self-proofs: the scanner above is exercised against synthetic
// trees so a future regression of the detector itself (not just of the
// production code) is caught here.
// ---------------------------------------------------------------------------

// writeFixtureFile writes one parseable Go source file into dir.
func writeFixtureFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
}

// provenPostLedgerStub is the minimal wrapper contract the detector trusts:
// a referenceType parameter forwarded unchanged to CreateTransaction.
const provenPostLedgerStub = `package fixture

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
)

type Svc struct{ ledgerRepo ledgerepo.LedgerRepository }

func (s *Svc) postLedger(ctx context.Context, tx db.Tx, op string, idempotencyKey, referenceType string, referenceID uuid.UUID, orderID, paymentID *uuid.UUID, entries []ledgerepo.Entry) error {
	_, _, err := s.ledgerRepo.CreateTransaction(ctx, tx, idempotencyKey, referenceType, referenceID, orderID, paymentID, entries)
	return err
}
`

func classifiedSet() map[string]bool {
	out := make(map[string]bool)
	for _, ref := range finance.SellerPayableClassifiedReferenceTypes() {
		out[ref] = true
	}
	return out
}

// The choke-point shape must be traced: a SELLER_PAYABLE producer posting
// through the proven postLedger wrapper is detected, and an unclassified
// reference type through the same wrapper is reported (the main test would
// fail on it).
func TestDetectorTracesPostLedgerIndirection(t *testing.T) {
	dir := t.TempDir()
	writeFixtureFile(t, dir, "wrapper.go", provenPostLedgerStub)
	writeFixtureFile(t, dir, "producer.go", `package fixture

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
)

func (s *Svc) RecordKnown(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error {
	sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, sellerID)
	if err != nil {
		return err
	}
	_ = sellerPayableID
	return s.postLedger(ctx, tx, "RecordKnown", "known_1", "order_release", uuid.New(), nil, nil, nil)
}

func (s *Svc) RecordMystery(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error {
	sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, sellerID)
	if err != nil {
		return err
	}
	_ = sellerPayableID
	return s.postLedger(ctx, tx, "RecordMystery", "mystery_1", "mystery_ref_xyz", uuid.New(), nil, nil, nil)
}
`)

	found, problems := collectSellerPayableProducers(dir)
	require.Empty(t, problems, "proven wrapper with literal reference types must scan cleanly")
	require.Contains(t, found, "order_release", "postLedger-mediated producer must be detected")
	require.Contains(t, found, "mystery_ref_xyz", "unclassified postLedger-mediated producer must be detected")

	// Negative proof: the main test's classification check would fail on
	// this tree because mystery_ref_xyz is not classified.
	require.NotContains(t, classifiedSet(), "mystery_ref_xyz",
		"fixture must use a reference type outside the canonical classification")
}

// The direct shape must keep working: producers calling CreateTransaction
// with a literal are detected, and unclassified ones are reported.
func TestDetectorTracesDirectCreateTransaction(t *testing.T) {
	dir := t.TempDir()
	writeFixtureFile(t, dir, "direct.go", `package fixture

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
)

type Direct struct{ ledgerRepo ledgerepo.LedgerRepository }

func (s *Direct) RecordDirect(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error {
	sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, sellerID)
	if err != nil {
		return err
	}
	_, _, err = s.ledgerRepo.CreateTransaction(ctx, tx, "direct_1", "partial_refund_release", uuid.New(), nil, nil, []ledgerepo.Entry{{AccountID: sellerPayableID}})
	return err
}

func (s *Direct) RecordMysteryDirect(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error {
	sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, sellerID)
	if err != nil {
		return err
	}
	_, _, err = s.ledgerRepo.CreateTransaction(ctx, tx, "direct_2", "mystery_direct_abc", uuid.New(), nil, nil, []ledgerepo.Entry{{AccountID: sellerPayableID}})
	return err
}
`)

	found, problems := collectSellerPayableProducers(dir)
	require.Empty(t, problems)
	require.Contains(t, found, "partial_refund_release")
	require.Contains(t, found, "mystery_direct_abc")
	require.NotContains(t, classifiedSet(), "mystery_direct_abc")
}

// A non-literal reference type through either shape must be a hard problem,
// never a silent pass.
func TestDetectorRejectsNonLiteralReferenceType(t *testing.T) {
	dir := t.TempDir()
	writeFixtureFile(t, dir, "wrapper.go", provenPostLedgerStub)
	writeFixtureFile(t, dir, "dynamic.go", `package fixture

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
)

func (s *Svc) RecordDynamic(ctx context.Context, tx db.Tx, sellerID uuid.UUID, refType string) error {
	sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, sellerID)
	if err != nil {
		return err
	}
	_ = sellerPayableID
	return s.postLedger(ctx, tx, "RecordDynamic", "dyn_1", refType, uuid.New(), nil, nil, nil)
}
`)

	_, problems := collectSellerPayableProducers(dir)
	require.NotEmpty(t, problems, "dynamic reference type must be reported, not silently passed")
	require.Contains(t, problems[0], "not a string literal")
}

// An unprovable postLedger-shaped call (no proven wrapper in the tree) must
// be reported instead of trusted by name.
func TestDetectorRejectsUnprovenPostLedgerIndirection(t *testing.T) {
	dir := t.TempDir()
	writeFixtureFile(t, dir, "unproven.go", `package fixture

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
)

type Unproven struct{ ledgerRepo ledgerepo.LedgerRepository }

// NOTE: deliberately NOT the proven wrapper contract — referenceType is
// rewritten before reaching the ledger, so the detector must not trust it.
func (s *Unproven) postLedger(ctx context.Context, tx db.Tx, op string, idempotencyKey, referenceType string) error {
	_, _, err := s.ledgerRepo.CreateTransaction(ctx, tx, idempotencyKey, "hardcoded_ref", uuid.New(), nil, nil, nil)
	return err
}

func (s *Unproven) RecordViaUnproven(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error {
	sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, sellerID)
	if err != nil {
		return err
	}
	_ = sellerPayableID
	return s.postLedger(ctx, tx, "RecordViaUnproven", "unproven_1", "whatever_ref")
}
`)

	_, problems := collectSellerPayableProducers(dir)
	require.NotEmpty(t, problems, "unproven indirection must be reported, not trusted by name")
}
