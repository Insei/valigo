package valigo

import (
	"cmp"
	"context"
	"maps"
	"reflect"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/insei/fmap/v3"

	"github.com/insei/valigo/internal/helper"
	"github.com/insei/valigo/internal/zero"
	"github.com/insei/valigo/shared"
)

// Validator holds validation rules of the configured types.
type Validator struct {
	validators      map[reflect.Type]shared.ValidationFn
	constraints     map[reflect.Type][]shared.Constraint
	helper          *helper.Helper
	errorMode       ErrorMode
	customTransform bool
	transformError  func(errs []shared.Error) []error
}

// ValidateTyped validates obj using the pipeline configured for its type.
// obj is a pointer to the configured struct. A struct value is validated by a shallow copy:
// modifications like Trim of its direct fields are not visible to the caller, but values
// behind pointers and slice elements are shared with the caller and can be modified.
// It returns nil if there are no errors, no rules for the obj type or obj is a nil pointer.
func (v *Validator) ValidateTyped(ctx context.Context, obj any) []shared.Error {
	errs, buf := v.validate(ctx, obj)
	result := slices.Clone(errs)
	releaseErrorBuffer(errs, buf)
	return result
}

func (v *Validator) validate(ctx context.Context, obj any) ([]shared.Error, *[]shared.Error) {
	validate, ok := v.validators[reflect.TypeOf(obj)]
	if !ok {
		validate, obj = v.byValue(obj)
	} else if dataPtr(obj) == nil {
		return nil, nil
	}
	if validate == nil {
		return nil, nil
	}
	buf := errBuffers.Get().(*[]shared.Error)
	errs := validate(ctx, v.helper, obj, (*buf)[:0])
	if len(errs) == 0 {
		*buf = errs[:0]
		errBuffers.Put(buf)
		return nil, nil
	}
	return errs, buf
}

func releaseErrorBuffer(errs []shared.Error, buf *[]shared.Error) {
	if buf == nil {
		return
	}
	clear(errs)
	*buf = errs[:0]
	errBuffers.Put(buf)
}

// errBuffers reuses the buffers the rules append the errors to, so a validation allocates only the returned errors.
var errBuffers = sync.Pool{New: func() any { return new([]shared.Error) }}

type plainError struct {
	message  string
	location string
}

func (e plainError) Error() string {
	return shared.Error{Message: e.message, Location: e.location}.Error()
}

func transformPlainErrors(errs []shared.Error) []error {
	result := make([]error, len(errs))
	for i, err := range errs {
		result[i] = plainError{message: err.Message, location: err.Location}
	}
	return result
}

type validationPlan struct {
	validators []shared.ValidationFn
	parallel   bool
}

func validationTerminal(_ context.Context, _ shared.Helper, _ any, errs []shared.Error) []shared.Error {
	return errs
}

func chainedPipeline(validators []shared.ValidationFn, stopAfterFailure bool) shared.ValidationFn {
	next := shared.ValidationFn(validationTerminal)
	for i := len(validators) - 1; i >= 0; i-- {
		validator, following := validators[i], next
		if stopAfterFailure {
			next = func(ctx context.Context, h shared.Helper, obj any, errs []shared.Error) []shared.Error {
				errs = validator(ctx, h, obj, errs)
				if len(errs) != 0 {
					return errs
				}
				return following(ctx, h, obj, errs)
			}
			continue
		}
		next = func(ctx context.Context, h shared.Helper, obj any, errs []shared.Error) []shared.Error {
			return following(ctx, h, obj, validator(ctx, h, obj, errs))
		}
	}
	return next
}

func sequentialPipeline(validators []shared.ValidationFn) shared.ValidationFn {
	return chainedPipeline(validators, false)
}

// parallelBuffers reuses the per-field buffer slots of concurrent validations.
var parallelBuffers = sync.Pool{New: func() any { return new([]*[]shared.Error) }}

func parallelPipeline(validators []shared.ValidationFn) shared.ValidationFn {
	return func(ctx context.Context, h shared.Helper, obj any, errs []shared.Error) []shared.Error {
		if len(validators) == 0 {
			return errs
		}
		slots := parallelBuffers.Get().(*[]*[]shared.Error)
		if cap(*slots) < len(validators) {
			*slots = make([]*[]shared.Error, len(validators))
		}
		results := (*slots)[:len(validators)]
		var next atomic.Uint64
		var wg sync.WaitGroup
		for range min(len(validators), runtime.GOMAXPROCS(0)) {
			wg.Go(func() {
				for {
					i := int(next.Add(1)) - 1
					if i >= len(validators) {
						return
					}
					buf := errBuffers.Get().(*[]shared.Error)
					*buf = validators[i](ctx, h, obj, (*buf)[:0])
					results[i] = buf
				}
			})
		}
		wg.Wait()
		for i, buf := range results {
			errs = append(errs, (*buf)...)
			clear(*buf)
			*buf = (*buf)[:0]
			errBuffers.Put(buf)
			results[i] = nil
		}
		*slots = results
		parallelBuffers.Put(slots)
		return errs
	}
}

func parallelFirstFailurePipeline(validators []shared.ValidationFn) shared.ValidationFn {
	return func(ctx context.Context, h shared.Helper, obj any, errs []shared.Error) []shared.Error {
		if len(validators) == 0 {
			return errs
		}
		slots := parallelBuffers.Get().(*[]*[]shared.Error)
		if cap(*slots) < len(validators) {
			*slots = make([]*[]shared.Error, len(validators))
		}
		results := (*slots)[:len(validators)]
		var next atomic.Uint64
		var winner atomic.Int64
		winner.Store(-1)
		var wg sync.WaitGroup
		for range min(len(validators), runtime.GOMAXPROCS(0)) {
			wg.Go(func() {
				for {
					i := int(next.Add(1)) - 1
					if i >= len(validators) {
						return
					}
					buf := errBuffers.Get().(*[]shared.Error)
					*buf = validators[i](ctx, h, obj, (*buf)[:0])
					results[i] = buf
					if len(*buf) > 0 {
						winner.CompareAndSwap(-1, int64(i))
					}
					if winner.Load() >= 0 {
						return
					}
				}
			})
		}
		wg.Wait()
		failed := int(winner.Load())
		for i, buf := range results {
			if buf == nil {
				continue
			}
			if i == failed {
				errs = append(errs, (*buf)...)
			}
			clear(*buf)
			*buf = (*buf)[:0]
			errBuffers.Put(buf)
			results[i] = nil
		}
		*slots = results
		parallelBuffers.Put(slots)
		return errs
	}
}

func firstFailurePipeline(validators []shared.ValidationFn) shared.ValidationFn {
	return chainedPipeline(validators, true)
}

// byValue returns the pipeline and a pointer to the copy of obj if obj is a value of the configured struct.
func (v *Validator) byValue(obj any) (shared.ValidationFn, any) {
	val := reflect.ValueOf(obj)
	if !val.IsValid() || val.Kind() == reflect.Pointer {
		return nil, obj
	}
	validate, ok := v.validators[reflect.PointerTo(val.Type())]
	if !ok {
		return nil, obj
	}
	ptr := reflect.New(val.Type())
	ptr.Elem().Set(val)
	return validate, ptr.Interface()
}

// Validate is similar to ValidateTyped, but returns errors transformed by the errors transformer.
// It returns nil if there are no errors.
func (v *Validator) Validate(ctx context.Context, obj any) []error {
	errs, buf := v.validate(ctx, obj)
	if len(errs) == 0 {
		return nil
	}
	result := v.transformError(errs)
	releaseErrorBuffer(errs, buf)
	return result
}

// dataPtr returns the data pointer of the interface value, i.e. the pointer itself for pointer values.
func dataPtr(v any) unsafe.Pointer {
	return (*[2]unsafe.Pointer)(unsafe.Pointer(&v))[1]
}

// Constraints returns the rules of the configured structs that JSON Schema can express, see shared.Constraint,
// for the generators of the schemas of the API. The structs are sorted by their names, the rules are in the order
// of the configuration.
func (v *Validator) Constraints() []shared.Constraint {
	types := slices.SortedFunc(maps.Keys(v.constraints), func(a, b reflect.Type) int { return cmp.Compare(a.String(), b.String()) })
	var result []shared.Constraint
	for _, t := range types {
		result = append(result, v.constraints[t]...)
	}
	return result
}

// GetHelper returns the helper object associated with the Validator instance.
func (v *Validator) GetHelper() shared.Helper {
	return v.helper
}

// New creates a new Validator instance with default values for storage and helper.
// It also applies any options passed to the function to the new instance.
func New(opts ...Option) *Validator {
	v := &Validator{
		validators:  make(map[reflect.Type]shared.ValidationFn),
		constraints: make(map[reflect.Type][]shared.Constraint),
		helper:      helper.New(),
		transformError: func(errs []shared.Error) []error {
			errsNew := make([]error, len(errs))
			for i, err := range errs {
				errsNew[i] = err
			}
			return errsNew
		},
	}
	for _, opt := range opts {
		opt.apply(v)
	}
	if v.helper.FieldSet() == shared.PlainErrorFields && !v.customTransform {
		v.transformError = transformPlainErrors
	}
	return v
}

// Configure configures validation rules for the struct type T, replacing the rules of previous Configure calls for T.
// fn receives a model with all nested pointer structs allocated, rules are configured
// by pointers to the model fields. Configure panics on invalid configuration,
// call it on application start and not concurrently with Validate.
func Configure[T any](v *Validator, fn func(builder Configurator[T], m *T)) {
	t := reflect.TypeFor[*T]()
	delete(v.validators, t)
	delete(v.constraints, reflect.TypeFor[T]())
	model := new(T)
	fields, err := fmap.GetFrom(model)
	if err != nil {
		panic(err)
	}
	// allocate all pointer fields values recursively
	zero.Must(model)
	plan := &validationPlan{}
	b := &builder[T]{v: v, obj: model, fields: fields, rules: plan}
	fn(Configurator[T]{b: b}, model)
	pipeline := sequentialPipeline
	switch {
	case plan.parallel && v.errorMode == StopAfterFirstFailure:
		pipeline = parallelFirstFailurePipeline
	case plan.parallel:
		pipeline = parallelPipeline
	case v.errorMode == StopAfterFirstFailure:
		pipeline = firstFailurePipeline
	}
	v.validators[t] = pipeline(plan.validators)
}
