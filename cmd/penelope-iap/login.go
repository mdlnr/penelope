package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("/usr/bin/open", url)
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return errors.New("could not open the system browser")
	}
	go cmd.Wait()
	return nil
}

func callback(host, state string, codes chan<- string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		q := r.URL.Query()
		if r.Method != http.MethodGet || r.Host != host || r.URL.Path != "/callback" || len(q["state"]) != 1 || q.Get("state") != state {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		code := q.Get("code")
		if len(q["code"]) != 1 || q.Has("error") {
			code = ""
		}
		select {
		case codes <- code:
			_, _ = io.WriteString(w, "Return to Penelope sign-in in your terminal. You can close this tab.")
		default:
			w.WriteHeader(http.StatusConflict)
		}
	}
}

// A one-time browser redirect on loopback is needed only during interactive
// sign-in. It accepts a single state-bound authorization code and then closes.
func (s settings) login(parent context.Context, open func(string) error) error {
	ctx, cancel := context.WithTimeout(parent, 3*time.Minute)
	defer cancel()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return errors.New("could not open the one-time Google sign-in callback")
	}
	host := listener.Addr().String()
	cfg := s.oauth()
	cfg.RedirectURL = "http://" + host + "/callback"
	verifier, state, nonce := oauth2.GenerateVerifier(), oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	codes := make(chan string, 1)
	server := &http.Server{Handler: callback(host, state, codes), ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second,
		MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	defer server.Close()
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = server.Serve(listener)
	}()
	url := cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oauth2.AccessTypeOffline,
		oauth2.SetAuthURLParam("nonce", nonce), oauth2.SetAuthURLParam("hd", s.Domain),
		oauth2.SetAuthURLParam("prompt", "select_account consent"))
	if err := open(url); err != nil {
		return err
	}
	var code string
	select {
	case code = <-codes:
		if code == "" {
			return errors.New("Google sign-in cancelled or denied")
		}
	case <-stopped:
		return errors.New("Google sign-in callback stopped")
	case <-ctx.Done():
		return errors.New("Google sign-in timed out")
	}
	if err := server.Shutdown(ctx); err != nil {
		return errors.New("could not finish the sign-in callback")
	}
	token, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil || token.RefreshToken == "" {
		return errors.New("Google sign-in did not return an offline grant")
	}
	if _, err := s.verified(ctx, token, nonce); err != nil {
		return err
	}
	if err := keyring.Set(s.service(), s.Domain, token.RefreshToken); err != nil {
		return errors.New("could not save the login in the system credential store")
	}
	fmt.Println("Google login saved in the system credential store.")
	return nil
}
