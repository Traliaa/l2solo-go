package bootstrap

import (
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestUnavailable(t *testing.T) {
	for _, status := range []int{200, 403, 404, 503, 504, 0} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if status == 0 {
				<-r.Context().Done()
				return
			}
			w.WriteHeader(status)
		}))
		client := srv.Client()
		if status == 0 {
			client.Timeout = 100 * time.Millisecond
		}
		_, err := check(client, srv.URL+"/patch", t.TempDir(), "Interlude", nil)
		srv.Close()
		if err == nil || errors.Is(err, ErrUnavailable) != (status == 0 || status >= 500) {
			t.Errorf("status %d: %v", status, err)
		}
	}
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	_, err := check(srv.Client(), srv.URL+"/patch", t.TempDir(), "Interlude", nil)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestCertificateFailureIsNotOffline(t *testing.T) {
	err := &url.Error{Op: "Get", URL: "https://example.invalid", Err: x509.UnknownAuthorityError{}}
	if errors.Is(transferError(err), ErrUnavailable) {
		t.Fatal("certificate failure classified as outage")
	}
}
