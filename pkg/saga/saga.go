// Package saga runs an ordered sequence of steps, each with its own
// compensation, and rolls back everything that already succeeded —
// in reverse order — the moment any step fails. It takes no view of
// what "compensating" means for a given step: reversing a ledger entry,
// releasing a reservation, cancelling a request are all just a
// Step.Compensate func to this package. A caller building a ledger-style
// saga should compensate by appending a reversing entry, never by
// deleting or mutating the original one — see this kit's wallet-ledger
// service and its own ADR for why.
package saga

import (
	"context"
	"errors"
	"fmt"
)

// Step is one unit of work in a Saga. Execute performs the step;
// Compensate undoes it, and is only ever called for a step whose
// Execute already succeeded. Compensate may be nil for a step with
// nothing to undo (a pure read, an idempotent check).
type Step struct {
	Name       string
	Execute    func(ctx context.Context) error
	Compensate func(ctx context.Context) error
}

// Run executes steps in order. If one fails, Run compensates every
// previously-succeeded step, in reverse order, then returns an error
// describing both the original failure and the compensation outcome.
// A step that fails is never itself compensated — it didn't succeed,
// so there's nothing for it to undo.
func Run(ctx context.Context, steps []Step) error {
	completed := make([]Step, 0, len(steps))

	for _, step := range steps {
		if err := step.Execute(ctx); err != nil {
			compensationErr := compensate(ctx, completed)
			return &FailedError{
				StepName:        step.Name,
				Err:             err,
				CompensationErr: compensationErr,
			}
		}
		completed = append(completed, step)
	}

	return nil
}

// compensate rolls back every step in completed, in reverse order,
// continuing even if one compensation fails — a failed compensation is
// never a reason to skip the rest; each is a separate side effect that
// independently needs undoing. Every compensation error is joined
// together (errors.Join), not just the first one: a caller resolving
// this by hand needs to see every step that didn't clean up, not only
// the first.
func compensate(ctx context.Context, completed []Step) error {
	var errs []error

	for i := len(completed) - 1; i >= 0; i-- {
		step := completed[i]
		if step.Compensate == nil {
			continue
		}
		if err := step.Compensate(ctx); err != nil {
			errs = append(errs, fmt.Errorf("compensate %q: %w", step.Name, err))
		}
	}

	return errors.Join(errs...)
}

// FailedError is what Run returns when a step fails. It always
// describes the step that failed and the error it returned; it
// describes a compensation failure too, when one happened, as a
// separate field — never merged into one undifferentiated message, so
// a caller can tell "the saga failed, and rolled back cleanly" apart
// from "the saga failed, and rollback itself left something stuck."
type FailedError struct {
	StepName        string
	Err             error
	CompensationErr error
}

func (e *FailedError) Error() string {
	if e.CompensationErr == nil {
		return fmt.Sprintf("saga: step %q failed: %v (compensated successfully)", e.StepName, e.Err)
	}
	return fmt.Sprintf("saga: step %q failed: %v (compensation also failed: %v)", e.StepName, e.Err, e.CompensationErr)
}

func (e *FailedError) Unwrap() error {
	return e.Err
}
