package contracts

type causedError struct {
	error
	cause error
}

func (e causedError) Unwrap() []error { return []error{e.error, e.cause} }

// WithCause keeps the outer message and status while the recorded origin of cause stays reachable (OB-30).
func WithCause(outer, cause error) error { return causedError{error: outer, cause: cause} }
