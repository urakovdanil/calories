// Command adduser prints a generated password and the USERS entry for a new
// user. It depends only on internal/app/usecase/auth, so it builds without the frontend.
//
//	go run ./cmd/adduser <name>
package main

import (
	"fmt"
	"os"

	"calorie_tracker/internal/app/usecase/auth"
)

func main() {
	if len(os.Args) != 2 || !auth.ValidUserName(os.Args[1]) {
		fmt.Fprintln(os.Stderr, "usage: adduser <name>   (lowercase a-z, 0-9, _ . -, max 32)")
		os.Exit(2)
	}
	name := os.Args[1]
	pw := auth.GeneratePassword()
	hash, err := auth.HashPassword(pw)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("User:     %s\nPassword: %s\n\nAppend this entry to USERS (entries separated by ';'):\n%s:%s\n", name, pw, name, hash)
}
