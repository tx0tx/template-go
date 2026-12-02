package templatego_test

import (
	"fmt"

	"github.com/tx0tx/template-go/pkg/templatego"
)

func ExampleSlug() {
	fmt.Println(templatego.Slug("Hello, World! It's Go 1.27"))
	// Output: hello-world-it-s-go-1-27
}

func ExampleSlug_options() {
	fmt.Println(templatego.Slug("The quick brown fox", templatego.WithStopWords("the"), templatego.WithMaxLength(9)))
	// Output: quick-bro
}
