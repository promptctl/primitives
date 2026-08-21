package lruany

import "fmt"

// unimplemented builds the panic message for a surface that has been declared
// but not yet given a body. It exists so the wording lives in one place while
// each stub still panics *inline* — Go has no non-returning function, so a
// helper that panicked on the caller's behalf would leave the caller needing a
// `return` of zero values, and a stub that returns zero values is exactly the
// quietly-plausible cache this skeleton must not be.
//
// Every reference to this function disappears as the owning ticket lands its
// body; when the last one goes, so does this file.
func unimplemented(method, owner string) string {
	return fmt.Sprintf("primitives/lruany: %s has no implementation yet (owned by %s)", method, owner)
}
