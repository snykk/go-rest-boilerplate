package main

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"testing"
)

// received is what a handler built by echo received.
type received struct {
	Method        string `json:"method"`
	Target        string `json:"target"`
	Authorization string `json:"authorization"`
	ContentType   string `json:"content_type"`
	Body          string `json:"body"`
}

// echo returns a handler that answers every request with status and, as its JSON body, what it received.
func echo(status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(received{
			Method:        r.Method,
			Target:        r.URL.RequestURI(),
			Authorization: r.Header.Get("Authorization"),
			ContentType:   r.Header.Get("Content-Type"),
			Body:          string(body),
		})
	})
}

// answer returns a handler that answers every request with status and body.
func answer(status int, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
}

// login returns a handler that serves POST /v1/auth/login for one account, as the identity module does: the
// account's credentials get a token pair, any others a 401 invalid_credentials problem.
func login(email, password string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var credentials struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&credentials); err != nil ||
			credentials.Email != email || credentials.Password != password {
			answer(http.StatusUnauthorized, `{"code":"invalid_credentials"}`).ServeHTTP(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"access_token":"access-token","refresh_token":"refresh-token","token_type":"Bearer"}`)
	})
	return mux
}

// do sends the request to the handler, with the token as its bearer token unless it is "" and the payload as
// its JSON body unless it is nil. A response with the wanted status is decoded into the result; any other
// status is a *problemError holding that status and the code of the problem document, if any, which
// hasProblem finds.
func TestClientDo(t *testing.T) {
	tCases := []struct {
		name       string
		handler    http.Handler
		token      string
		method     string
		target     string
		payload    any
		status     int
		wantResult received
		wantErr    error
	}{
		{
			name:       "a response with the wanted status is decoded into the result",
			handler:    echo(http.StatusOK),
			method:     http.MethodGet,
			target:     "/v1/articles?limit=100",
			status:     http.StatusOK,
			wantResult: received{Method: http.MethodGet, Target: "/v1/articles?limit=100"},
		},
		{
			name:    "the token is sent as a bearer token and the payload as a JSON body",
			handler: echo(http.StatusCreated),
			token:   "access-token",
			method:  http.MethodPost,
			target:  "/v1/articles",
			payload: map[string]string{"slug": "hello-world"},
			status:  http.StatusCreated,
			wantResult: received{
				Method:        http.MethodPost,
				Target:        "/v1/articles",
				Authorization: "Bearer access-token",
				ContentType:   "application/json",
				Body:          `{"slug":"hello-world"}`,
			},
		},
		{
			name:    "another status is a problem error with that status and the problem's code",
			handler: answer(http.StatusConflict, `{"code":"slug_taken","title":"Conflict"}`),
			token:   "access-token",
			method:  http.MethodPost,
			target:  "/v1/articles",
			payload: map[string]string{"slug": "hello-world"},
			status:  http.StatusCreated,
			wantErr: &problemError{status: http.StatusConflict, code: "slug_taken"},
		},
		{
			name:    "another status without a problem document is a problem error without a code",
			handler: answer(http.StatusBadGateway, "bad gateway"),
			method:  http.MethodGet,
			target:  "/v1/articles",
			status:  http.StatusOK,
			wantErr: &problemError{status: http.StatusBadGateway},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			api := client{handler: tc.handler}
			var got received

			err := api.do(t.Context(), tc.token, tc.method, tc.target, tc.payload, &got, tc.status)

			if !reflect.DeepEqual(err, tc.wantErr) {
				t.Fatalf("do = %v, want %v", err, tc.wantErr)
			}
			if problem, ok := tc.wantErr.(*problemError); ok && !hasProblem(err, problem.code) {
				t.Errorf("hasProblem(%v, %q) = false, want true", err, problem.code)
			}
			if got != tc.wantResult {
				t.Errorf("do decoded %+v, want %+v", got, tc.wantResult)
			}
		})
	}
}

// signIn signs in through POST /v1/auth/login and returns the access token of the response; a refused sign-in
// is a *problemError with status 401 and no token.
func TestClientSignIn(t *testing.T) {
	tCases := []struct {
		name      string
		password  string
		wantToken string
		wantErr   error
	}{
		{
			name:      "the access token of the login response is returned",
			password:  "editor-password",
			wantToken: "access-token",
		},
		{
			name:     "a refused sign-in is a problem error with status 401",
			password: "another-password",
			wantErr:  &problemError{status: http.StatusUnauthorized, code: "invalid_credentials"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			api := client{handler: login("editor@example.com", "editor-password")}

			got, err := api.signIn(t.Context(), "editor@example.com", tc.password)

			if !reflect.DeepEqual(err, tc.wantErr) {
				t.Fatalf("signIn = %v, want %v", err, tc.wantErr)
			}
			if got != tc.wantToken {
				t.Errorf("signIn = %q, want %q", got, tc.wantToken)
			}
		})
	}
}
