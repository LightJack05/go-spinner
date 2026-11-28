//go:build !unix

package spinner

// run on platforms without fd redirection support just calls fn, so output
// is never garbled by a spinner it cannot coordinate with.
func run(message string, fn func() error, cfg *config) error {
	return fn()
}
