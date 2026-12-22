package shared

import "context"

type predicateFn[T any] func(ctx context.Context, h Helper, obj any, v *T) bool

type checkInstruction[T any] struct {
	predicate predicateFn[T]
	run       checkFn[T]
	plan      errorPlan[T]
}

func (i checkInstruction[T]) when(cond func(context.Context, T) bool) checkInstruction[T] {
	if i.predicate != nil {
		predicate := i.predicate
		i.predicate = func(ctx context.Context, h Helper, obj any, v *T) bool {
			if v == nil || !cond(ctx, *v) {
				return true
			}
			return predicate(ctx, h, obj, v)
		}
	} else {
		run := i.run
		i.run = func(ctx context.Context, h Helper, obj any, v *T, errs []Error) []Error {
			if v == nil || !cond(ctx, *v) {
				return errs
			}
			return run(ctx, h, obj, v, errs)
		}
	}
	return i
}

func runInstructions[T any](instructions []checkInstruction[T], ctx context.Context, h Helper, obj any, v *T, errs []Error) []Error {
	for _, instruction := range instructions {
		if instruction.predicate == nil {
			errs = instruction.run(ctx, h, obj, v, errs)
			continue
		}
		if instruction.predicate(ctx, h, obj, v) {
			continue
		}
		errs = append(errs, instruction.plan.build(ctx, v))
	}
	return errs
}
