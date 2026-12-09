package rt

import "iter"

// Error conversion.  While &error is not zero, a run-time error does not
// end the program: &error is decreased, the error is kept for
// &errornumber, &errortext and &errorvalue, and the operation fails.
//
// An error is a Go panic, and what makes it a failure is a function that
// recovers from it.  In a program that mentions &error the translator
// wraps each operation that can raise an error in one of the Try
// functions below; other programs have none of this.

// Errors is &error.
var Errors = Int(0)

type errorsVar struct{}

var ErrorsVar = varV(errorsVar{})

func (errorsVar) Get() V       { return Errors }
func (errorsVar) Set(v V) bool { SetErrors(v); return true }

func SetErrors(v V) { Errors = Int(toInt(v)) }

// lastError is the last error that became a failure.
var lastError *Error

// converted is called with what a panic gave.  If that is an error and
// &error is not zero, the error is noted; otherwise the panic goes on.
func converted(r any) {
	e, ok := r.(*Error)
	if !ok || Errors.n == 0 {
		panic(r)
	}
	Errors.n--
	lastError = e
}

// Try returns the value of f, or fails if f raises an error.
func Try(f func() V) (v V, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			converted(r)
			v, ok = Null, false
		}
	}()
	return f(), true
}

// TryOf is Try for an f whose value is not an Icon value.
func TryOf[T any](f func() T) (v T, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			converted(r)
			ok = false
		}
	}()
	return f(), true
}

// Try2 is Try for an f that can itself fail.
func Try2(f func() (V, bool)) (v V, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			converted(r)
			v, ok = Null, false
		}
	}()
	return f()
}

// TryIs is Try for a condition.
func TryIs(f func() bool) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			converted(r)
			ok = false
		}
	}()
	return f()
}

// TryDo is Try for an f that is called for what it does.
func TryDo(f func()) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			converted(r)
			ok = false
		}
	}()
	f()
	return true
}

// TrySeq is Try for a generator: an error in making it, or in getting
// its next result, ends the results.  An error in what is done with a
// result is not the generator's.
func TrySeq(f func() iter.Seq[V]) iter.Seq[V] {
	return func(yield func(V) bool) {
		inBody := false
		defer func() {
			if r := recover(); r != nil {
				if inBody {
					panic(r)
				}
				converted(r)
			}
		}()
		for v := range f() {
			inBody = true
			more := yield(v)
			inBody = false
			if !more {
				return
			}
		}
	}
}

// ErrorNumber, ErrorText and ErrorValue are &errornumber, &errortext and
// &errorvalue: they fail if no error has become a failure, or if
// errorclear has been called since.
func ErrorNumber() iter.Seq[V] {
	return func(yield func(V) bool) {
		if lastError != nil {
			yield(Int(lastError.Num))
		}
	}
}

func ErrorText() iter.Seq[V] {
	return func(yield func(V) bool) {
		if lastError != nil {
			yield(Str(lastError.Msg))
		}
	}
}

func ErrorValue() iter.Seq[V] {
	return func(yield func(V) bool) {
		if lastError != nil && lastError.HasVal {
			yield(lastError.Val)
		}
	}
}

// ErrorClear is errorclear().
func ErrorClear() V {
	lastError = nil
	return Null
}
