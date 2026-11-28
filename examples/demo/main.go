// Command demo shows the spinner with output from fmt, log and a child
// process. Run with -ctx to cancel the work on Ctrl+C via signal.NotifyContext
// instead of letting SIGINT terminate the program.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"time"

	spinner "github.com/LightJack05/go-spinner"
)

func main() {
	useCtx := flag.Bool("ctx", false, "cancel work on Ctrl+C instead of exiting")
	flag.Parse()

	ctx := context.Background()
	if *useCtx {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
	}

	err := spinner.Run("Doing important work", func() error {
		for i := 1; i <= 3; i++ {
			fmt.Printf("step %d via fmt\n", i)
			log.Printf("step %d via log", i)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
		}
		cmd := exec.CommandContext(ctx, "sh", "-c", "echo child stdout; echo child stderr >&2; sleep 2")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}, spinner.WithFinalMessage("✔ done", "✘ failed"))

	fmt.Println("Run returned:", err)
}
