# go-spinner

> [!IMPORTANT]
> AI generated.

A docker-compose-style terminal spinner for Go CLIs. While your function runs,
a braille spinner sits on the bottom line of the terminal. Everything written
to stdout and stderr in the meantime, by `fmt`, `log` or child processes,
still appears and scrolls above it. When the function returns, the spinner
line is removed and your program carries on.

```go
import spinner "github.com/LightJack05/go-spinner"

err := spinner.Run("Pulling images", func() error {
    return pull(ctx, ref)
})
```

Options:

```go
spinner.Run(msg, fn,
    spinner.WithFrames([]string{"▖", "▘", "▝", "▗"}), // default: spinner.Braille
    spinner.WithInterval(100*time.Millisecond),       // default: 80ms
    spinner.WithFinalMessage("✔ pulled", "✘ pull failed"),
)
```

## Behaviour

- `Run` returns exactly the error `fn` returned. If `fn` panics, the terminal
  is restored and the panic continues.
- The spinner is drawn on stderr, and only if stderr is a terminal. Otherwise
  (CI, `2> file`) `fn` just runs, with no capture.
- stdout and stderr are captured at the file-descriptor level, and only while
  they are terminals. Output redirected to a file or pipe is left alone.
- Output is printed line by line. If a line without a trailing newline is
  still unfinished after 100ms, it is printed on its own line. Ordering
  *between* stdout and stderr is not guaranteed, since they travel through
  separate pipes.
- A nested `Run` inside `fn` just calls its function.
- Supported on Linux, macOS and other Unixes. On Windows, `Run` calls `fn`
  with no spinner.

## Signals

The library installs no signal handlers and never puts the terminal into raw
mode, so Ctrl+C sends SIGINT to your program and its children as usual. By
default Go exits immediately; in that case the last spinner frame stays on
screen and any output still in the pipe is lost. To shut down cleanly,
cancel the work instead:

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
defer stop()
err := spinner.Run("Working", func() error { return work(ctx) })
```

## Development

```sh
nix develop -c go test -race ./...
nix develop -c go run ./examples/demo        # add -ctx to try cancellation
```
