package toolset

import "context"

// Runner is the port mason time-limit runs a command through. Run returns
// ctx.Err(), wrapped, when the context ends first, and an error naming the
// exit when the command fails.
type Runner interface {
	Run(ctx context.Context, command Command) error
}
