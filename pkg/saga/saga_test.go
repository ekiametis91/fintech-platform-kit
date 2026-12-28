package saga

import (
	"context"
	"errors"
	"testing"
)

func TestRun(t *testing.T) {
	sentinelStep2 := errors.New("step 2 failed")
	sentinelCompensation := errors.New("compensation of step 1 failed")

	tests := []struct {
		name string
		// buildSteps receives a mutable trace slice to record the
		// order Execute/Compensate calls actually happen in, so each
		// test can assert on ordering, not just on the final error.
		buildSteps     func(trace *[]string) []Step
		wantErr        bool
		wantStepName   string
		wantCompensate bool
		wantTrace      []string
	}{
		{
			name: "every step succeeds, nothing is compensated",
			buildSteps: func(trace *[]string) []Step {
				return []Step{
					recordingStep("debit", trace, nil, nil),
					recordingStep("credit", trace, nil, nil),
				}
			},
			wantErr:   false,
			wantTrace: []string{"execute:debit", "execute:credit"},
		},
		{
			name: "second step fails, first step is compensated",
			buildSteps: func(trace *[]string) []Step {
				return []Step{
					recordingStep("debit", trace, nil, nil),
					recordingStep("credit", trace, sentinelStep2, nil),
				}
			},
			wantErr:      true,
			wantStepName: "credit",
			wantTrace:    []string{"execute:debit", "execute:credit", "compensate:debit"},
		},
		{
			name: "third step fails, first and second are compensated in reverse order",
			buildSteps: func(trace *[]string) []Step {
				return []Step{
					recordingStep("reserve-inventory", trace, nil, nil),
					recordingStep("charge-card", trace, nil, nil),
					recordingStep("ship-order", trace, sentinelStep2, nil),
				}
			},
			wantErr:      true,
			wantStepName: "ship-order",
			wantTrace: []string{
				"execute:reserve-inventory", "execute:charge-card", "execute:ship-order",
				"compensate:charge-card", "compensate:reserve-inventory",
			},
		},
		{
			name: "a step with no Compensate is simply skipped during rollback",
			buildSteps: func(trace *[]string) []Step {
				steps := []Step{
					recordingStep("read-only-check", trace, nil, nil),
					recordingStep("charge-card", trace, sentinelStep2, nil),
				}
				steps[0].Compensate = nil
				return steps
			},
			wantErr:      true,
			wantStepName: "charge-card",
			wantTrace:    []string{"execute:read-only-check", "execute:charge-card"},
		},
		{
			name: "a failing compensation is still reported, and does not stop other compensations",
			buildSteps: func(trace *[]string) []Step {
				return []Step{
					recordingStep("debit", trace, nil, sentinelCompensation),
					recordingStep("credit", trace, nil, nil),
					recordingStep("notify", trace, sentinelStep2, nil),
				}
			},
			wantErr:        true,
			wantStepName:   "notify",
			wantCompensate: true,
			wantTrace: []string{
				"execute:debit", "execute:credit", "execute:notify",
				"compensate:credit", "compensate:debit",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var trace []string
			err := Run(context.Background(), tt.buildSteps(&trace))

			if (err != nil) != tt.wantErr {
				t.Fatalf("Run() error = %v, wantErr = %v", err, tt.wantErr)
			}

			if tt.wantErr {
				var failed *FailedError
				if !errors.As(err, &failed) {
					t.Fatalf("Run() error = %T, want *FailedError", err)
				}
				if failed.StepName != tt.wantStepName {
					t.Fatalf("FailedError.StepName = %q, want %q", failed.StepName, tt.wantStepName)
				}
				if tt.wantCompensate && failed.CompensationErr == nil {
					t.Fatal("FailedError.CompensationErr = nil, want a compensation error")
				}
				if !tt.wantCompensate && failed.CompensationErr != nil {
					t.Fatalf("FailedError.CompensationErr = %v, want nil", failed.CompensationErr)
				}
			}

			if !equalTrace(trace, tt.wantTrace) {
				t.Fatalf("execution trace = %v, want %v", trace, tt.wantTrace)
			}
		})
	}
}

func recordingStep(name string, trace *[]string, executeErr, compensateErr error) Step {
	return Step{
		Name: name,
		Execute: func(ctx context.Context) error {
			*trace = append(*trace, "execute:"+name)
			return executeErr
		},
		Compensate: func(ctx context.Context) error {
			*trace = append(*trace, "compensate:"+name)
			return compensateErr
		},
	}
}

func equalTrace(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
