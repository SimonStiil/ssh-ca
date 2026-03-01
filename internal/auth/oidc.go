package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type Provider struct {
	provider      *oidc.Provider
	oauth2Config  oauth2.Config
	verifier      *oidc.IDTokenVerifier
	requiredGroup string
}

type UserInfo struct {
	Username string
	Email    string
	Groups   []string
}

func NewProvider(ctx context.Context, issuer, clientID, clientSecret, redirectURL, requiredGroup string) (*Provider, error) {
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc provider init: %w", err)
	}

	return &Provider{
		provider: provider,
		oauth2Config: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Endpoint:     provider.Endpoint(),
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email", "groups"},
		},
		verifier:      provider.Verifier(&oidc.Config{ClientID: clientID}),
		requiredGroup: requiredGroup,
	}, nil
}

func (p *Provider) AuthCodeURL(state string) string {
	return p.oauth2Config.AuthCodeURL(state)
}

func (p *Provider) Exchange(ctx context.Context, code string) (*UserInfo, error) {
	token, err := p.oauth2Config.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("token exchange: %w", err)
	}

	// Verify the ID token is present and valid, but don't rely on it for claims.
	// Authelia puts user info (groups, username) in the UserInfo endpoint, not the ID token.
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok {
		return nil, fmt.Errorf("no id_token in response")
	}
	if _, err := p.verifier.Verify(ctx, rawIDToken); err != nil {
		return nil, fmt.Errorf("id_token verification: %w", err)
	}

	// Fetch full claims from the UserInfo endpoint
	userInfoResp, err := p.provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
	if err != nil {
		return nil, fmt.Errorf("userinfo fetch: %w", err)
	}

	var claims struct {
		PreferredUsername string   `json:"preferred_username"`
		Email             string   `json:"email"`
		Groups            []string `json:"groups"`
	}
	if err := userInfoResp.Claims(&claims); err != nil {
		return nil, fmt.Errorf("userinfo claims parse: %w", err)
	}

	username := claims.PreferredUsername
	if username == "" {
		username = claims.Email
	}

	return &UserInfo{
		Username: username,
		Email:    claims.Email,
		Groups:   claims.Groups,
	}, nil
}

func (p *Provider) HasRequiredGroup(user *UserInfo) bool {
	for _, g := range user.Groups {
		if g == p.requiredGroup {
			return true
		}
	}
	return false
}

func GenerateState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}
