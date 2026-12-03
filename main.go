package main

import (
	"fmt"
	"os"

	"gitpawned/internal"
)

func main() {
	email := "dra-gon2005@outlook.fr"

	breaches, err := internal.CheckPawnedEmail(email)
	if err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	internal.PrintBreaches(email, breaches)
}
