package spinner_test

import (
	"fmt"
	"time"

	spinner "github.com/LightJack05/go-spinner"
)

func ExampleRun() {
	err := spinner.Run("Pulling images", func() error {
		time.Sleep(10 * time.Millisecond)
		return nil
	})
	fmt.Println("err:", err)
	// Output: err: <nil>
}
