/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING ERROR CHAIN (OB-31, OB-32)

 1. Role:
    - WithCause keeps the cause in the error chain without adding its text to the client-visible message.
 2. Invariants:
    - Error() is the outer message only; errors.Is/As reach both the outer error and the cause.
    - Zero inline comments below this header.
*/
package contracts

type causedError struct {
	error
	cause error
}

func (e causedError) Unwrap() []error { return []error{e.error, e.cause} }

func WithCause(err, cause error) error {
	if err == nil || cause == nil {
		return err
	}
	return causedError{error: err, cause: cause}
}
