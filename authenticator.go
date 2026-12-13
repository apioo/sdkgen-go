package sdkgen

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type AuthenticatorInterface interface {
	Intercept(*http.Request) (*http.Request, error)
}

type AnonymousAuthenticator struct {
}

func (authenticator *AnonymousAuthenticator) Intercept(req *http.Request) (*http.Request, error) {
	return req, nil
}

type HttpBasicAuthenticator struct {
	Credentials HttpBasic
}

func (authenticator *HttpBasicAuthenticator) Intercept(req *http.Request) (*http.Request, error) {
	var auth = base64.StdEncoding.EncodeToString([]byte(authenticator.Credentials.UserName + ":" + authenticator.Credentials.Password))
	req.Header.Add("Authorization", "Basic "+auth)

	return req, nil
}

type HttpBearerAuthenticator struct {
	Credentials HttpBearer
}

func (authenticator *HttpBearerAuthenticator) Intercept(req *http.Request) (*http.Request, error) {
	req.Header.Add("Authorization", "Bearer "+authenticator.Credentials.Token)

	return req, nil
}

type ApiKeyAuthenticator struct {
	Credentials ApiKey
}

func (authenticator *ApiKeyAuthenticator) Intercept(req *http.Request) (*http.Request, error) {
	if authenticator.Credentials.In == "query" {
		query := req.URL.Query()
		query.Set(authenticator.Credentials.Name, authenticator.Credentials.Token)
		req.URL.RawQuery = query.Encode()
	} else {
		req.Header.Add(authenticator.Credentials.Name, authenticator.Credentials.Token)
	}

	return req, nil
}

type OAuth2Authenticator struct {
	Credentials OAuth2
}

func (authenticator *OAuth2Authenticator) Intercept(req *http.Request) (*http.Request, error) {
	accessToken, err := authenticator.GetAccessToken(true, 60*10)
	if err != nil {
		return nil, err
	}

	req.Header.Add("Authorization", "Bearer "+accessToken)

	return req, nil
}

func (authenticator *OAuth2Authenticator) BuildRedirectUrl(redirectUrl string, scopes []string, state string) (string, error) {
	authUrl, err := url.Parse(authenticator.Credentials.AuthorizationUrl)
	if err != nil {
		return "", errors.New("could not parse authorization url")
	}

	query := authUrl.Query()
	query.Set("response_type", "code")
	query.Set("client_id", authenticator.Credentials.ClientId)

	if redirectUrl != "" {
		query.Set("redirect_uri", redirectUrl)
	}

	if len(scopes) == 0 {
		scopes = authenticator.Credentials.Scopes
	}

	if len(scopes) > 0 {
		query.Set("scope", strings.Join(scopes, " "))
	}

	if state != "" {
		query.Set("state", state)
	}

	authUrl.RawQuery = query.Encode()

	return authUrl.String(), nil
}

func (authenticator *OAuth2Authenticator) FetchAccessTokenByCode(code string) (AccessToken, error) {
	var httpClient = HttpClientFactory(&HttpBasicAuthenticator{
		Credentials: HttpBasic{
			UserName: authenticator.Credentials.ClientId,
			Password: authenticator.Credentials.ClientSecret,
		},
	})

	data := url.Values{}
	data.Set("grant_type", "authorization_code")
	data.Set("code", code)

	req, err := http.NewRequest("POST", authenticator.Credentials.TokenUrl, strings.NewReader(data.Encode()))
	if err != nil {
		return AccessToken{}, &AccessTokenRequestError{Message: "could not create access token request", Err: err}
	}

	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpClient.Do(req)
	if err != nil {
		return AccessToken{}, &AccessTokenRequestError{Message: "could not request access token", Err: err}
	}

	return authenticator.ParseTokenResponse(resp)
}

func (authenticator *OAuth2Authenticator) FetchAccessTokenByClientCredentials() (AccessToken, error) {
	var httpClient = HttpClientFactory(&HttpBasicAuthenticator{
		Credentials: HttpBasic{
			UserName: authenticator.Credentials.ClientId,
			Password: authenticator.Credentials.ClientSecret,
		},
	})

	data := url.Values{}
	data.Set("grant_type", "client_credentials")

	if len(authenticator.Credentials.Scopes) > 0 {
		data.Set("scope", strings.Join(authenticator.Credentials.Scopes, " "))
	}

	req, err := http.NewRequest("POST", authenticator.Credentials.TokenUrl, strings.NewReader(data.Encode()))
	if err != nil {
		return AccessToken{}, &AccessTokenRequestError{Message: "could not create access token request", Err: err}
	}

	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpClient.Do(req)
	if err != nil {
		return AccessToken{}, &AccessTokenRequestError{Message: "could not request access token", Err: err}
	}

	return authenticator.ParseTokenResponse(resp)
}

func (authenticator *OAuth2Authenticator) FetchAccessTokenByRefresh(refreshToken string) (AccessToken, error) {
	var httpClient = HttpClientFactory(&HttpBasicAuthenticator{
		Credentials: HttpBasic{
			UserName: authenticator.Credentials.ClientId,
			Password: authenticator.Credentials.ClientSecret,
		},
	})

	data := url.Values{}
	data.Set("grant_type", "refresh_token")
	data.Set("refresh_token", refreshToken)

	req, err := http.NewRequest("POST", authenticator.Credentials.TokenUrl, strings.NewReader(data.Encode()))
	if err != nil {
		return AccessToken{}, &AccessTokenRequestError{Message: "could not create access token request", Err: err}
	}

	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpClient.Do(req)
	if err != nil {
		return AccessToken{}, &AccessTokenRequestError{Message: "could not request access token", Err: err}
	}

	token, err := authenticator.ParseTokenResponse(resp)
	if err != nil || token.RefreshToken != "" {
		return token, err
	}

	token.RefreshToken = refreshToken

	return token, authenticator.Credentials.TokenStore.Persist(token)
}

func (authenticator *OAuth2Authenticator) GetAccessToken(automaticRefresh bool, expireThreshold int64) (string, error) {
	timestamp := time.Now().Unix()

	accessToken, err := authenticator.Credentials.TokenStore.Get()
	if err == nil && accessToken.AccessToken != "" {
		// a token without expiration is valid until the server rejects it
		if accessToken.ExpiresIn == 0 || accessToken.GetExpiresInTimestamp() > (timestamp+expireThreshold) {
			return accessToken.AccessToken, nil
		}

		if automaticRefresh && accessToken.RefreshToken != "" {
			accessToken, err = authenticator.FetchAccessTokenByRefresh(accessToken.RefreshToken)
			if err != nil {
				return "", fmt.Errorf("could not refresh access token: %w", err)
			}

			return accessToken.AccessToken, nil
		}
	}

	accessToken, err = authenticator.FetchAccessTokenByClientCredentials()
	if err != nil {
		return "", fmt.Errorf("could not obtain access token: %w", err)
	}

	return accessToken.AccessToken, nil
}

func (authenticator *OAuth2Authenticator) ParseTokenResponse(resp *http.Response) (AccessToken, error) {
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return AccessToken{}, &InvalidAccessTokenError{Message: "could not obtain access token, received a non successful status code: " + resp.Status, StatusCode: resp.StatusCode}
	}

	respBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return AccessToken{}, &AccessTokenRequestError{Message: "could not read access token response", Err: err}
	}

	var token AccessToken
	err = json.Unmarshal(respBody, &token)
	if err != nil {
		return AccessToken{}, &InvalidAccessTokenError{Message: "could not parse access token response: " + err.Error(), StatusCode: resp.StatusCode}
	}

	if token.AccessToken == "" {
		return AccessToken{}, &InvalidAccessTokenError{Message: "the token response contains no access token", StatusCode: resp.StatusCode}
	}

	// persist an absolute timestamp, otherwise the token would never expire
	if token.ExpiresIn != 0 {
		token.ExpiresIn = token.GetExpiresInTimestamp()
	}

	err = authenticator.Credentials.TokenStore.Persist(token)
	if err != nil {
		return AccessToken{}, err
	}

	return token, nil
}
