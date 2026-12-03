package internal

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const proxyListURL = "https://raw.githubusercontent.com/maximilianfeix/free-proxy-list/main/http.txt"

var (
	proxies    []string
	proxyOnce  sync.Once
	proxyErr   error
	proxyIndex atomic.Uint64
)

func loadProxies() {
	proxyOnce.Do(func() {
		client := &http.Client{
			Timeout: 10 * time.Second,
		}

		resp, err := client.Get(proxyListURL)
		if err != nil {
			proxyErr = err
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			proxyErr = fmt.Errorf("proxy list returned status %d", resp.StatusCode)
			return
		}

		scanner := bufio.NewScanner(resp.Body)

		for scanner.Scan() {
			address := strings.TrimSpace(scanner.Text())
			if address == "" {
				continue
			}

			proxies = append(proxies, "http://"+address)

			// Keep a manageable pool.
			if len(proxies) >= 200 {
				break
			}
		}

		if err := scanner.Err(); err != nil {
			proxyErr = err
			return
		}

		if len(proxies) == 0 {
			proxyErr = errors.New("no proxies available")
		}
	})
}

func fetchJSON(targetURL string, result any) error {
	loadProxies()

	if proxyErr != nil {
		return proxyErr
	}

	start := int(proxyIndex.Add(1)-1) % len(proxies)

	for i := 0; i < len(proxies); i++ {
		proxyURL, err := url.Parse(proxies[(start+i)%len(proxies)])
		if err != nil {
			continue
		}

		transport := &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
		}

		client := &http.Client{
			Transport: transport,
			Timeout:   12 * time.Second,
		}

		req, err := http.NewRequest(http.MethodGet, targetURL, nil)
		if err != nil {
			transport.CloseIdleConnections()
			return err
		}

		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "RepoSentinel")

		resp, err := client.Do(req)
		if err != nil {
			transport.CloseIdleConnections()
			continue
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			transport.CloseIdleConnections()
			continue
		}

		err = decodeJSON(resp, result)

		transport.CloseIdleConnections()

		if err == nil {
			return nil
		}
	}

	return errors.New("all proxies failed")
}

func decodeJSON(resp *http.Response, result any) error {
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(result)
}
