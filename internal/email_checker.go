package internal

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/fatih/color"
)

type XposedOrNotResponse struct {
	Breaches [][]string `json:"breaches"`
	Email    string     `json:"email"`
	Status   string     `json:"status"`
}

// CheckPawnedEmail checks whether an email appears in known data breaches.
func CheckPawnedEmail(email string) ([]string, error) {
	email = strings.TrimSpace(email)

	if email == "" {
		return nil, fmt.Errorf("email address cannot be empty")
	}

	const endpoint = "https://api.xposedornot.com/v1/check-email/"

	req, err := http.NewRequest(
		http.MethodGet,
		endpoint+url.PathEscape(email),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Accept", "application/json")

	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to XposedOrNot: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read API response: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("email %q was not found in the breach database", email)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"XposedOrNot returned HTTP %d: %s",
			resp.StatusCode,
			strings.TrimSpace(string(body)),
		)
	}

	var result XposedOrNotResponse

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse API response: %w", err)
	}

	if strings.EqualFold(result.Status, "error") {
		return nil, fmt.Errorf("email lookup failed: %s", strings.TrimSpace(string(body)))
	}

	if len(result.Breaches) == 0 {
		return []string{}, nil
	}

	return result.Breaches[0], nil
}

// PrintBreaches displays the email breach results in the terminal.
func PrintBreaches(email string, breaches []string) {
	title := color.New(color.FgCyan, color.Bold)
	success := color.New(color.FgGreen, color.Bold)
	warning := color.New(color.FgYellow, color.Bold)
	errorColor := color.New(color.FgRed, color.Bold)
	muted := color.New(color.FgHiBlack)

	title.Println("\n========== XPOSEDORNOT ==========")

	fmt.Printf("%s %s\n",
		color.CyanString("[+] Email:"),
		color.WhiteString(email),
	)

	if len(breaches) == 0 {
		success.Println("[+] No breaches found!")
		title.Println("================================")
		return
	}

	fmt.Printf("%s %s\n",
		color.RedString("[!] Breaches:"),
		color.RedString("%d", len(breaches)),
	)

	fmt.Println()
	warning.Println("Compromised Services:")

	for i, breach := range breaches {
		fmt.Printf("  %s %s\n",
			color.HiBlackString("%02d.", i+1),
			errorColor.Sprint(breach),
		)
	}

	fmt.Println()
	muted.Println("--------------------------------")

	fmt.Printf("%s %s\n",
		color.YellowString("[!] Total compromised services:"),
		color.RedString("%d", len(breaches)),
	)

	title.Println("================================")
}
