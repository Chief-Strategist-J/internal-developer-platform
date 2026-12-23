package contracts

type causedError struct {
	error
	cause error
}

func (e causedError) Unwrap() []error { return []error{e.error, e.cause} }

func WithCause(public, cause error) error { return causedError{error: public, cause: cause} }
