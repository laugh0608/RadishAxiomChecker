package bundle

import (
	"testing"

	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

func TestCoreProductionCountsKeysAndRoot(t *testing.T) {
	usage, err := coreIRUsage([]byte(`{"rows":[{"id":"1"}]}`), strictjson.Limits{
		MaxBytes: 100, MaxDepth: 10, MaxItems: 100, MaxSteps: 100,
	})
	if err != nil || usage.values != 6 || usage.depth != 3 {
		t.Fatalf("production P1 usage = %+v, %v", usage, err)
	}
}

func TestCoreProductionLimitsRequireClosedOrderedInventory(t *testing.T) {
	run := executionV02{Mode: "strict-ir-v0.2", Limits: []limitV02{
		{Name: "max-input-bytes", Unit: "byte", Value: "4927"},
		{Name: "max-nesting", Unit: "level", Value: "128"},
		{Name: "max-values", Unit: "value", Value: "1000000"},
	}}
	if limits, ok := coreProductionLimits(run); !ok || limits.ir.bytes != 4927 {
		t.Fatalf("production limits = %+v, %v", limits, ok)
	}
	run.Limits[2] = run.Limits[1]
	if _, ok := coreProductionLimits(run); ok {
		t.Fatal("accepted duplicate bound production limit")
	}
}
