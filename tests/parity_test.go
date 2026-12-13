package tests

// The behaviour which is tested here is identical in all SDKgen client libraries

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/apioo/sdkgen-go/v2"
)

func TestParityQuery(t *testing.T) {
	var parser = sdkgen.NewParser("https://api.acme.com")
	var missing *string

	query := parser.QueryWithStruct(map[string]interface{}{
		"float":   13.0,
		"list":    []string{"a", "b"},
		"empty":   "",
		"missing": missing,
		"args": struct {
			Big int `json:"big"`
		}{Big: 1000000},
	}, []string{"args"})

	AssertEquals(t, query.Encode(), "big=1000000&float=13&list=a%2Cb")
}

func TestParityAcceptHeader(t *testing.T) {
	var accept []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accept = r.Header.Values("Accept")
	}))
	defer server.Close()

	client, _ := sdkgen.NewClient(server.URL, sdkgen.Anonymous{})
	req, _ := http.NewRequest("GET", server.URL, nil)
	req.Header.Set("Accept", "text/plain")
	resp, err := client.HttpClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if len(accept) != 1 || accept[0] != "text/plain" {
		t.Errorf("got %q", accept)
	}
}

func TestParityRedirectUrl(t *testing.T) {
	authenticator := sdkgen.OAuth2Authenticator{Credentials: sdkgen.OAuth2{
		ClientId:         "id",
		AuthorizationUrl: "https://api.acme.com/auth?tenant=1",
		Scopes:           []string{"a", "b"},
	}}

	redirectUrl, err := authenticator.BuildRedirectUrl("", nil, "")
	if err != nil {
		t.Fatal(err)
	}

	parsed, _ := url.Parse(redirectUrl)

	AssertEquals(t, parsed.Query().Get("tenant"), "1")
	AssertEquals(t, parsed.Query().Get("scope"), "a b")
}

func tokenServer(status int, bodies []string, grants *[]string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*grants = append(*grants, r.PostFormValue("grant_type"))
		w.WriteHeader(status)
		w.Write([]byte(bodies[min(len(*grants), len(bodies))-1]))
	}))
}

func min(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestParityAccessTokenLifetime(t *testing.T) {
	// a token without lifetime and token type is used until the end
	var grants []string
	server := tokenServer(200, []string{`{"access_token":"first"}`}, &grants)
	defer server.Close()

	authenticator := sdkgen.OAuth2Authenticator{Credentials: sdkgen.OAuth2{TokenUrl: server.URL, TokenStore: sdkgen.NewMemoryTokenStore()}}
	for i := 0; i < 2; i++ {
		token, err := authenticator.GetAccessToken(true, 600)
		if err != nil {
			t.Fatal(err)
		}
		AssertEquals(t, token, "first")
	}

	if len(grants) != 1 {
		t.Errorf("got %q", grants)
	}
}

func TestParityAccessTokenExpiresSoon(t *testing.T) {
	// without a refresh token a new token is requested
	var grants []string
	server := tokenServer(200, []string{`{"access_token":"first","expires_in":60}`, `{"access_token":"second","expires_in":3600}`}, &grants)
	defer server.Close()

	authenticator := sdkgen.OAuth2Authenticator{Credentials: sdkgen.OAuth2{TokenUrl: server.URL, TokenStore: sdkgen.NewMemoryTokenStore()}}
	for _, expected := range []string{"first", "second", "second"} {
		token, err := authenticator.GetAccessToken(true, 600)
		if err != nil {
			t.Fatal(err)
		}
		AssertEquals(t, token, expected)
	}
}

func TestParityAccessTokenError(t *testing.T) {
	var grants []string
	server := tokenServer(500, []string{`<html>`}, &grants)
	defer server.Close()

	client, _ := sdkgen.NewClient(server.URL, sdkgen.OAuth2{TokenUrl: server.URL, TokenStore: sdkgen.NewMemoryTokenStore()})
	req, _ := http.NewRequest("GET", server.URL, nil)
	_, err := client.HttpClient.Do(req)

	var tokenError *sdkgen.InvalidAccessTokenError
	if !errors.As(err, &tokenError) || tokenError.StatusCode != 500 {
		t.Errorf("got %v", err)
	}
}
