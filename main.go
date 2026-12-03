package main

import (
	"emails_grabber/internal"
)

func main() {
	alphabet := "abcdefghijklmnopqrstuvwxyz0123456789-"
	for length := 1; length <= 36; length++ {
		current := make([]byte, length)

		for i := range current {
			current[i] = alphabet[0]
		}

		for {
			internal.Executer(string(current))

			i := length - 1

			for i >= 0 && current[i] == alphabet[len(alphabet)-1] {
				current[i] = alphabet[0]
				i--
			}

			if i < 0 {
				break
			}

			for j := 0; j < len(alphabet); j++ {
				if current[i] == alphabet[j] {
					current[i] = alphabet[j+1]
					break
				}
			}
		}
	}
}
