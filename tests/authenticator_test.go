package tests

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/apioo/sdkgen-go/v2"
)

func TestPathEscape(t *testing.T) {
	var parser = sdkgen.NewParser("https://api.acme.com/")

	got := parser.Url("/foo/:bar", Map("bar", "a/b c?d#e"))

	AssertEquals(t, got, "https://api.acme.com/foo/a%2Fb%20c%3Fd%23e")
}

func TestClientRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(r.RequestURI))
	}))
	defer server.Close()

	client, err := sdkgen.NewClient(server.URL+"/", sdkgen.ApiKey{Token: "secret", Name: "key", In: "query"})
	if err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest("GET", client.Parser.Url("/foo/:bar", Map("bar", "a/b"))+"?page=1", nil)
	resp, err := client.HttpClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	body := make([]byte, 128)
	length, _ := resp.Body.Read(body)

	AssertEquals(t, string(body[:length]), "/foo/a%2Fb?key=secret&page=1")
	AssertEquals(t, req.URL.RawQuery, "page=1")
}

func TestBuildRedirectUrl(t *testing.T) {
	authenticator := sdkgen.OAuth2Authenticator{Credentials: sdkgen.OAuth2{
		ClientId:         "id",
		AuthorizationUrl: "https://api.acme.com/auth",
	}}

	redirectUrl, err := authenticator.BuildRedirectUrl("https://app.acme.com", []string{"foo", "bar"}, "state")
	if err != nil {
		t.Fatal(err)
	}

	parsed, _ := url.Parse(redirectUrl)

	AssertEquals(t, parsed.Query().Get("response_type"), "code")
	AssertEquals(t, parsed.Query().Get("client_id"), "id")
	AssertEquals(t, parsed.Query().Get("redirect_uri"), "https://app.acme.com")
	AssertEquals(t, parsed.Query().Get("scope"), "foo bar")
	AssertEquals(t, parsed.Query().Get("state"), "state")
}

func TestAccessToken(t *testing.T) {
	var grants []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		grants = append(grants, r.PostFormValue("grant_type"))
		if r.PostFormValue("grant_type") == "client_credentials" {
			w.Write([]byte(`{"access_token":"first","refresh_token":"refresh","expires_in":3600}`))
		} else {
			w.Write([]byte(`{"access_token":"second","expires_in":3600}`))
		}
	}))
	defer server.Close()

	store := sdkgen.NewMemoryTokenStore()
	authenticator := sdkgen.OAuth2Authenticator{Credentials: sdkgen.OAuth2{TokenUrl: server.URL, TokenStore: store}}

	// the token is fetched once and then taken from the store
	for i := 0; i < 2; i++ {
		token, err := authenticator.GetAccessToken(true, 600)
		if err != nil {
			t.Fatal(err)
		}

		AssertEquals(t, token, "first")
	}

	// a token which expires soon is refreshed
	token, err := authenticator.GetAccessToken(true, 7200)
	if err != nil {
		t.Fatal(err)
	}

	stored, _ := store.Get()

	AssertEquals(t, token, "second")
	AssertEquals(t, stored.RefreshToken, "refresh")

	if len(grants) != 2 || grants[1] != "refresh_token" {
		t.Errorf("unexpected token requests: %v", grants)
	}
}

func TestAccessTokenError(t *testing.T) {
	var apiCalls = 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			w.WriteHeader(http.StatusUnauthorized)
		} else {
			apiCalls++
		}
	}))
	defer server.Close()

	client, _ := sdkgen.NewClient(server.URL, sdkgen.OAuth2{TokenUrl: server.URL + "/token", TokenStore: sdkgen.NewMemoryTokenStore()})

	_, err := client.HttpClient.Get(server.URL + "/api")
	if err == nil || apiCalls != 0 {
		t.Errorf("the request must not be sent without a token, err=%v calls=%d", err, apiCalls)
	}
}
