package main

import (
	"fmt"
	"os"

	"gitpawned/models"
)

func main() {
	email := "dra-gon2005@outlook.fr"

	breaches, err := models.CheckPawnedEmail(email)
	if err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	models.PrintBreaches(email, breaches)
}
