package eval

import (
	"context"
	"testing"
)

// An expectation that is not met is a reason to fail, each on its own.
func TestApplyExpectReportsEachUnmetText(t *testing.T) {
	resp := map[string]any{"error": "a", "remediation": "b", "summary": "c"}
	for name, exp := range map[string]Expect{
		"error":       {ErrorContains: "x"},
		"remediation": {RemediationContains: "x"},
		"summary":     {SummaryContains: "x"},
	} {
		if got := applyExpect(resp, exp, ""); len(got) != 1 {
			t.Errorf("%s: %q", name, got)
		}
	}
}

type silentDispatcher struct{}

func (silentDispatcher) Dispatch(context.Context, string, map[string]any) (map[string]any, error) {
	return map[string]any{}, nil
}

// A scenario about choosing a tool that records no choice does not pass.
func TestRunOneFailsWithoutASelection(t *testing.T) {
	got := runOne(context.Background(), silentDispatcher{}, Scenario{Prompt: "check coverage"}, nil, nil, nil, nil, nil)
	if got.Passed || len(got.Reasons) == 0 {
		t.Fatalf("passed=%v %q", got.Passed, got.Reasons)
	}
}
