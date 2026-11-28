package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	// Start the application
	fmt.Println("Starting the application...")

	// Add your application start command here
	cmd := exec.Command("go", "run", "cmd/server/main.go")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to start application: %v\n", err)
		os.Exit(1)
	}
}