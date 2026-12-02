package slug_test

import (
	"fmt"

	"github.com/tx0tx/template-go/internal/slug"
)

func ExampleMake() {
	fmt.Println(slug.Make("Hello, World! It's Go 1.27"))
	// Output: hello-world-it-s-go-1-27
}
