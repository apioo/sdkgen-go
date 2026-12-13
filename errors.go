package sdkgen

// AccessTokenRequestError is returned in case the access token could not be requested
type AccessTokenRequestError struct {
	Message string
	Err     error
}

func (e *AccessTokenRequestError) Error() string {
	if e.Err == nil {
		return e.Message
	}

	return e.Message + ": " + e.Err.Error()
}

func (e *AccessTokenRequestError) Unwrap() error {
	return e.Err
}

// InvalidAccessTokenError is returned in case the server has not issued a usable access token
type InvalidAccessTokenError struct {
	Message    string
	StatusCode int
}

func (e *InvalidAccessTokenError) Error() string {
	return e.Message
}
