// Command penelope-iap signs one desktop user in to Google. It does not host,
// proxy or call MCP. Only the user's chosen client connects to Penelope.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
	"google.golang.org/api/idtoken"
)

const usage = "Usage: penelope-iap login | logout | headers | launch {copilot|opencode|vscode}"
const tokenEnv = "PENELOPE_IAP_ID_TOKEN"

var version = "development"

type settings struct {
	Domain    string `json:"hosted_domain"`
	Installed struct {
		ID     string `json:"client_id"`
		Secret string `json:"client_secret"`
	} `json:"installed"`
	Launchers map[string]string `json:"launchers"`
}

// Only the managed file beside the installed executable can select the Desktop
// OAuth client and launchers. Never load these settings from a project checkout.
func loadSettings() (settings, error) {
	var s settings
	exe, err := os.Executable()
	if err != nil {
		return s, err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return s, err
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "penelope-iap.json"))
	if err != nil || json.Unmarshal(raw, &s) != nil ||
		!regexp.MustCompile(`^[a-z0-9-]+\.apps\.googleusercontent\.com$`).MatchString(s.Installed.ID) ||
		s.Installed.Secret == "" || !regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`).MatchString(s.Domain) {
		return s, errors.New("install the team penelope-iap.json beside the executable")
	}
	return s, nil
}

func (s settings) oauth() oauth2.Config {
	return oauth2.Config{
		ClientID: s.Installed.ID, ClientSecret: s.Installed.Secret,
		Scopes: []string{"openid", "https://www.googleapis.com/auth/userinfo.email"},
		// Never send the Desktop secret or a refresh grant to a configurable URL.
		Endpoint: oauth2.Endpoint{AuthURL: "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL: "https://oauth2.googleapis.com/token", AuthStyle: oauth2.AuthStyleInParams},
	}
}

// A Google access token cannot stand in for the ID token accepted by IAP.
func (s settings) verified(ctx context.Context, token *oauth2.Token, nonce string) (string, error) {
	raw, _ := token.Extra("id_token").(string)
	p, err := idtoken.Validate(ctx, raw, s.Installed.ID)
	if err != nil || !s.validClaims(p, nonce) {
		return "", errors.New("Google did not confirm the requested organization and Desktop identity")
	}
	return raw, nil
}

func (s settings) validClaims(p *idtoken.Payload, nonce string) bool {
	email, _ := p.Claims["email"].(string)
	return (p.Issuer == "https://accounts.google.com" || p.Issuer == "accounts.google.com") &&
		p.Audience == s.Installed.ID && p.Subject != "" && p.Expires > time.Now().Unix()+60 &&
		p.Claims["email_verified"] == true && p.Claims["hd"] == s.Domain &&
		strings.HasSuffix(strings.ToLower(email), "@"+s.Domain) &&
		(nonce == "" || p.Claims["nonce"] == nonce)
}

func (s settings) service() string { return "penelope-iap/" + s.Installed.ID }

func (s settings) renew(parent context.Context) (string, error) {
	refresh, err := keyring.Get(s.service(), s.Domain)
	if err != nil || refresh == "" {
		return "", errors.New("unlock the system credential store and run penelope-iap login")
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	cfg := s.oauth()
	token, err := cfg.TokenSource(ctx, &oauth2.Token{RefreshToken: refresh}).Token()
	if err != nil {
		return "", errors.New("Google renewal failed. Check connectivity or run penelope-iap login again")
	}
	raw, err := s.verified(ctx, token, "")
	if err != nil {
		return "", err
	}
	if token.RefreshToken != "" && token.RefreshToken != refresh {
		if keyring.Set(s.service(), s.Domain, token.RefreshToken) != nil {
			return "", errors.New("could not update the system credential store")
		}
	}
	return raw, nil
}

func (s settings) launch(name string) (*exec.Cmd, error) {
	path := s.Launchers[name]
	if (name != "copilot" && name != "opencode" && name != "vscode") || !filepath.IsAbs(path) {
		return nil, errors.New("no team-approved executable configured for this client")
	}
	// A running OpenCode v2 background service retains its old environment.
	var args []string
	if name == "opencode" {
		args = append(args, "--standalone")
	}
	cmd := exec.Command(path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd, nil
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	s, err := loadSettings()
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, client)
	return s.command(ctx, args)
}

func (s settings) command(ctx context.Context, args []string) error {
	switch {
	case len(args) == 1 && args[0] == "login":
		return s.login(ctx, openBrowser)
	case len(args) == 1 && args[0] == "logout":
		if err := keyring.Delete(s.service(), s.Domain); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return errors.New("could not remove the saved login")
		}
		fmt.Println("Local login removed. Close any running clients to discard their cached ID tokens.")
		return nil
	case len(args) == 1 && args[0] == "headers":
		if info, err := os.Stdout.Stat(); err != nil || info.Mode()&os.ModeNamedPipe == 0 {
			return errors.New("headers may only be read through a client pipe")
		}
		raw, err := s.renew(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]string{"Authorization": "Bearer " + raw})
	case len(args) == 2 && args[0] == "launch":
		cmd, err := s.launch(args[1])
		if err != nil {
			return err
		}
		raw, err := s.renew(ctx)
		if err != nil {
			return err
		}
		cmd.Env = append(os.Environ(), tokenEnv+"="+raw)
		return cmd.Run()
	}
	return errors.New(usage)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("penelope-iap", version)
		return
	}
	if len(os.Args) == 2 && (os.Args[1] == "--help" || os.Args[1] == "help") {
		fmt.Println(usage)
		return
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
