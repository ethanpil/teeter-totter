package download

import (
	"errors"
	"net/http"
	"net/url"
)

var errInsecure = errors.New("only https addresses are allowed")

// newClient follows redirects to https only. Proxies come from the environment.
func newClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DisableCompression = true // sizes and ranges must describe the file itself
	return &http.Client{Transport: t, CheckRedirect: checkRedirect}
}

func checkRedirect(r *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	return checkURL(r.URL)
}

func checkURL(u *url.URL) error {
	if u.Scheme != "https" || u.Host == "" {
		return errInsecure
	}
	return nil
}
