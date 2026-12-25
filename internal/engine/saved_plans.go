package engine

import (
	"context"

	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/plans"
)

func (e *Engine) initSavedPlans() {
	if e == nil || e.Store == nil || e.Registry == nil {
		return
	}
	e.SavedPlans = plans.NewManager(e.Store, compare.FromRegistry(e.Registry), plans.Options{})
	_ = e.SavedPlans.Start()
}

// ListSavedPlans returns the cached saved plans in creation order.
func (e *Engine) ListSavedPlans() []plans.Plan {
	if e == nil || e.SavedPlans == nil {
		return nil
	}
	return e.SavedPlans.Plans()
}

// GetSavedPlan returns one saved plan snapshot.
func (e *Engine) GetSavedPlan(id string) (plans.Plan, bool) {
	if e == nil || e.SavedPlans == nil {
		return plans.Plan{}, false
	}
	return e.SavedPlans.Get(id)
}

// CreateSavedPlan validates and persists a new saved plan.
func (e *Engine) CreateSavedPlan(ctx context.Context, in plans.Input) (plans.Plan, error) {
	if e == nil || e.SavedPlans == nil {
		return plans.Plan{}, plans.ErrManagerClosed
	}
	return e.SavedPlans.Create(ctx, in)
}

// UpdateSavedPlan edits a saved plan while preserving its last run result.
func (e *Engine) UpdateSavedPlan(ctx context.Context, id string, in plans.Input) (plans.Plan, error) {
	if e == nil || e.SavedPlans == nil {
		return plans.Plan{}, plans.ErrManagerClosed
	}
	return e.SavedPlans.Update(ctx, id, in)
}

// DeleteSavedPlan removes a saved plan.
func (e *Engine) DeleteSavedPlan(ctx context.Context, id string) error {
	if e == nil || e.SavedPlans == nil {
		return plans.ErrManagerClosed
	}
	return e.SavedPlans.Delete(ctx, id)
}

// SetSavedPlanEnabled enables or pauses the daily schedule of a plan.
func (e *Engine) SetSavedPlanEnabled(ctx context.Context, id string, enabled bool) error {
	if e == nil || e.SavedPlans == nil {
		return plans.ErrManagerClosed
	}
	return e.SavedPlans.SetEnabled(ctx, id, enabled)
}

// RunSavedPlan executes a saved plan now. Scheduled runs share the same path.
func (e *Engine) RunSavedPlan(ctx context.Context, id string) (*plans.RunResult, error) {
	if e == nil || e.SavedPlans == nil {
		return nil, plans.ErrManagerClosed
	}
	return e.SavedPlans.Run(ctx, id)
}
