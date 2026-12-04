package accurate_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
)

func TestPostTenantDetectsOnlyVerifiedLoginForm(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		expired    bool
	}{
		{name: "login form", body: `<html><form action="/auth.do"><input name="j_username"><input name="j_password" type="password"></form></html>`, expired: true},
		{name: "arbitrary HTML", body: `<html><main>maintenance</main></html>`, expired: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(tc.body)) }))
			defer server.Close()
			client := accurate.NewClient(server.Client().Transport)
			_, err := client.PostTenant(context.Background(), &accurate.TenantSession{Host: server.URL, DSI: "dsi"}, "/accurate/test.do", url.Values{})
			if errors.Is(err, accurate.ErrSessionExpired) != tc.expired {
				t.Fatalf("err=%v, expired=%v", err, tc.expired)
			}
			if !tc.expired && err != nil {
				t.Fatalf("arbitrary HTML must remain a parse concern, got %v", err)
			}
		})
	}
}
