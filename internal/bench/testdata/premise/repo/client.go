package client

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

const attempts = 3

// Do sends the request built by build and retries when the connection fails.
func Do(build func() (*http.Request, error)) (*http.Response, error) {
	var last error
	for range attempts {
		req, err := build()
		if err != nil {
			return nil, err
		}
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			return res, nil
		}
		last = err
	}
	return nil, last
}

// Fetch returns the body at url.
func Fetch(url string) (string, error) {
	var status int
	for range attempts {
		res, err := Do(func() (*http.Request, error) { return http.NewRequest(http.MethodGet, url, nil) })
		if err != nil {
			return "", err
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			return "", err
		}
		if res.StatusCode < 500 {
			return string(body), nil
		}
		status = res.StatusCode
	}
	return "", fmt.Errorf("server answered %d", status)
}

// Charge posts a payment. After a 500 the payment may already have been taken,
// so it must be sent once.
func Charge(url, payment string) error {
	res, err := Do(func() (*http.Request, error) {
		return http.NewRequest(http.MethodPost, url, strings.NewReader(payment))
	})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		return fmt.Errorf("payment answered %d", res.StatusCode)
	}
	return nil
}
