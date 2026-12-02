package hseapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

// APIBase is HSE App X's API: the paths of Call start at it (/v3/…, /v2/…, or none).
const APIBase = "https://api.hseapp.ru"

// CallTimeout is one request of Call, the token's refresh included.
const CallTimeout = 20 * time.Second

// ErrNoLogin is Call's error while there is no login: the owner logs in from «Machine → HSE App X».
var ErrNoLogin = errors.New("HSE App X: login needed")

// Call is one request to HSE App X's API with the deadlines' tokens (D93): the same refresh, one at a time, so the
// rotating refresh token is never used twice; a 401 refreshes once and asks again. body nil sends none. The answer is
// decoded JSON with numbers as json.Number; a failing status is an *HTTPError, a session Keycloak ended ErrNoLogin.
func (h *HseApp) Call(ctx context.Context, method, path string, body any) (any, error) {
	if !h.Auth.LoggedIn() {
		return nil, ErrNoLogin
	}
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	base := h.API
	if base == "" {
		base = APIBase
	}
	for attempt := range 2 {
		token, err := h.Auth.AccessToken(ctx, h.Client, attempt == 1)
		var login *LoginNeededError
		if errors.As(err, &login) {
			return nil, ErrNoLogin
		}
		if err != nil {
			return nil, err
		}
		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}
		request, err := http.NewRequestWithContext(ctx, method, base+path, reader)
		if err != nil {
			return nil, err
		}
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Accept-Language", "ru")
		if payload != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		response, err := h.Client.Do(request)
		if err != nil {
			return nil, transport(err)
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
		response.Body.Close()
		if err != nil {
			return nil, transport(err)
		}
		if response.StatusCode == http.StatusUnauthorized && attempt == 0 {
			continue // revoked early: a fresh token, once
		}
		if response.StatusCode >= 400 {
			return nil, httpError(response)
		}
		return decode(data)
	}
	return nil, errors.New("unreachable")
}
