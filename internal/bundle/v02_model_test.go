package bundle

import (
	"strings"
	"testing"
	"time"

	"radishaxiom.dev/independent-checker-go/internal/axiomir"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
)

func TestAXSATResolvesAliasesAndRequiresEveryFreeSymbol(t *testing.T) {
	sorts := map[string]string{"s0": "Text", "s1": "Int", "d0": "Text", "s2": "Bool"}
	free := []axFreeSymbol{
		{axModelName: axModelName{"s0", "Text"}},
		{axModelName: axModelName{"s1", "Int"}},
		{axModelName: axModelName{"s2", "Bool"}},
	}
	valid := "sat ; captured\r\n(\n(define-fun s0 () Text d0) (define-fun d0 () Text (as @Text_20 Text))\n" +
		"(define-fun s1 () Int (- 9)) (define-fun s2 () Bool true))\n"
	limits := axModelLimits{AliasEdges: 5, DecodeSteps: 10000, Definitions: 100, IntegerDigits: 8,
		SyntaxDepth: 8, SyntaxNodes: 100, Tokens: 100, TokenBytes: 1000, ValueCells: 1000}
	model, err := axParseSAT([]byte(valid), sorts, free, &axModelBudget{limits: limits})
	if err != nil || model["s0"] != "@Text_20" || model["s1"] != "-9" || model["s2"] != "true" {
		t.Fatalf("resolved model = %v, %v", model, err)
	}
	for _, malformed := range []string{
		"sat ((define-fun s0 () Text @Text_20) (define-fun s2 () Bool true))",
		"sat ((define-fun s0 () Text d0) (define-fun d0 () Text s0) (define-fun s1 () Int 1) (define-fun s2 () Bool true))",
		"sat ((define-fun s0 () Text s1) (define-fun s1 () Int 1) (define-fun s2 () Bool true))",
		valid + "sat\n",
	} {
		if _, err := axParseSAT([]byte(malformed), sorts, free, &axModelBudget{limits: limits}); err == nil {
			t.Fatalf("accepted malformed frame %q", malformed)
		}
	}
	limits.TokenBytes = uint64(len(valid) - 1)
	if _, err := axParseSAT([]byte(valid), sorts, free, &axModelBudget{limits: limits}); err == nil {
		t.Fatal("accepted a frame beyond the lexical byte budget")
	} else if code, _ := rejection.CodeOf(err); code != rejection.ResourceLimit {
		t.Fatal(err)
	}
}

func TestAXFreeNamesUseLegacyTermOrderAndRejectSwappedOrigins(t *testing.T) {
	inputs := []axiomir.AXModelInput{{
		Name: "orders", Capacity: "3", Key: []string{"id"},
		Fields: []axiomir.AXModelField{{Name: "id", Sort: "Text"}, {Name: "net", Sort: "Int"}},
	}}
	budget := axModelBudget{limits: axModelLimits{InputSlots: 10, DecodeSteps: 10000, ValueCells: 1000, SymbolBytes: 4096}}
	budget.limits.Query.Base.Slots = 10
	free, err := axExpectedFree(inputs, []string{""}, &budget)
	if err != nil {
		t.Fatal(err)
	}
	// Legacy free names t12 and t13 sort before t2 and the first slot.
	want := []axFreeSymbol{
		{axModelName: axModelName{"s0", "Bool"}, port: "orders", slot: "1", component: "active"},
		{axModelName: axModelName{"s1", "Text"}, port: "orders", slot: "1", component: "0"},
		{axModelName: axModelName{"s2", "Int"}, port: "orders", slot: "1", component: "1"},
		{axModelName: axModelName{"s3", "Text"}},
		{axModelName: axModelName{"s4", "Bool"}, port: "orders", slot: "2", component: "active"},
		{axModelName: axModelName{"s5", "Text"}, port: "orders", slot: "2", component: "0"},
		{axModelName: axModelName{"s6", "Int"}, port: "orders", slot: "2", component: "1"},
		{axModelName: axModelName{"s7", "Bool"}, port: "orders", slot: "0", component: "active"},
		{axModelName: axModelName{"s8", "Text"}, port: "orders", slot: "0", component: "0"},
		{axModelName: axModelName{"s9", "Int"}, port: "orders", slot: "0", component: "1"},
	}
	for i := range want {
		if free[i] != want[i] {
			t.Fatalf("symbol %d = %+v, want %+v", i, free[i], want[i])
		}
	}
	query := "(set-logic QF_UFLIA)\n(declare-sort Text 0)\n"
	symbols := make([]any, 0, len(want))
	for _, symbol := range want {
		query += "(declare-const " + symbol.name + " " + symbol.sort + ")\n"
		origin := map[string]string{"kind": "text-literal", "value": symbol.literal}
		if symbol.component != "" {
			origin = map[string]string{"kind": "input", "interface": symbol.port, "slot": symbol.slot, "component": symbol.component}
		}
		symbols = append(symbols, map[string]any{"name": symbol.name, "sort": symbol.sort, "origin": origin})
	}
	query += "(assert true)\n(check-sat)\n"
	artifact := map[string]any{"format": "axiom-p4-query-symbols", "version": "0.1", "query_raw_digest": "query",
		"symbols": symbols, "derived": []map[string]string{}}
	if _, err := axVerifyModelSymbols(encodeV02(artifact), []byte(query), "query", free, &budget); err != nil {
		t.Fatal(err)
	}
	first, second := symbols[2].(map[string]any), symbols[6].(map[string]any)
	first["origin"], second["origin"] = second["origin"], first["origin"]
	if _, err := axVerifyModelSymbols(encodeV02(artifact), []byte(query), "query", free, &budget); err == nil ||
		!strings.Contains(err.Error(), "symbol origins") {
		t.Fatalf("expected a symbol-origin mismatch, got %v", err)
	}
}

// A projection consumes the same invocation collection budget as the
// incoming JSON. The item that crosses the limit prevents comparison and
// exhaustion remains sticky across later projections.
func TestAXModelComparisonChargesCumulativeItems(t *testing.T) {
	world := []any{map[string]any{"interface": "in", "rows": []any{map[string]string{"a": "\u2028"}}, "table_type": "table"}}
	exact := encodeV02(world)
	for _, test := range []struct {
		name        string
		remaining   uint64
		changeInput bool
		want        rejection.Code
	}{
		{name: "exact", remaining: 6},
		{name: "short even with different world", remaining: 5, changeInput: true, want: rejection.ResourceLimit},
		{name: "distinct world bytes", remaining: 6, changeInput: true, want: rejection.ConcreteCheckMismatch},
	} {
		t.Run(test.name, func(t *testing.T) {
			ledger := resourcebudget.New(func() time.Time { return time.Time{} })
			if err := ledger.Configure(resourcebudget.Limits{BundleBytes: 100, CollectionItems: 8 + test.remaining,
				JSONDepth: 32, SemanticSteps: 1000, WallClockMillis: 100, WorkingMemory: 1000}); err != nil {
				t.Fatal(err)
			}
			if err := ledger.Activate(); err != nil {
				t.Fatal(err)
			}
			if err := ledger.ChargeCollectionItems(8); err != nil {
				t.Fatal(err)
			}
			budget := axModelBudget{ledger: ledger}
			input := exact
			if test.changeInput {
				input = []byte(`[]`)
			}
			err := budget.compareJSON(input, world, 1024, "world bytes differ")
			if code, _ := rejection.CodeOf(err); code != test.want || (err != nil) != (test.want != "") {
				t.Fatalf("got %v, want %s", err, test.want)
			}
			if ledger.Snapshot().CollectionItems != 14 {
				t.Fatalf("world items were not all charged: %+v", ledger.Snapshot())
			}
			if test.want == rejection.ResourceLimit && ledger.Checkpoint() == nil {
				t.Fatal("resource exhaustion did not remain sticky")
			}
		})
	}
}
