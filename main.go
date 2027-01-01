// Fit for Duty is a small diary for food, training and the body: one binary and one database.
package main

import (
	"log"
	"os"

	"github.com/malik-steinert/fit-for-duty/internal/app"
)

func main() {
	if err := app.Main(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
