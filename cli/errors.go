package cli

import "errors"

// exitCodeOf extracts the exit code from an ExitError, falling back to 1.
func exitCodeOf(err error) int {
	var ee *ExitError
	if errors.As(err, &ee) {
		return ee.Code
	}
	return exitError
}
