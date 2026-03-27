package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

const (
	cookieAccess  = "rz_access"
	cookieRefresh = "rz_refresh"
	cookiePKCE    = "rz_pkce"
)

func (a *App) renderLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.tmpl.ExecuteTemplate(w, "login.html", nil); err != nil {
		http.Error(w, "Intern feil", http.StatusInternalServerError)
	}
}

func (a *App) handleAuthStart(w http.ResponseWriter, r *http.Request) {
	verifier, err := generateRandom(32)
	if err != nil {
		http.Error(w, "Intern feil", http.StatusInternalServerError)
		return
	}
	state, err := generateRandom(16)
	if err != nil {
		http.Error(w, "Intern feil", http.StatusInternalServerError)
		return
	}

	signed, err := signPKCE(verifier, state, a.cfg.SecretKey)
	if err != nil {
		http.Error(w, "Intern feil", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     cookiePKCE,
		Value:    signed,
		Path:     "/callback",
		HttpOnly: true,
		Secure:   a.cfg.Secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})

	params := url.Values{
		"response_type":         {"code"},
		"client_id":             {a.cfg.ClientID},
		"redirect_uri":          {a.cfg.AppURL + "/callback"},
		"scope":                 {"openid offline_access"},
		"state":                 {state},
		"code_challenge":        {codeChallenge(verifier)},
		"code_challenge_method": {"S256"},
	}
	http.Redirect(w, r, a.cfg.FusionAuthURL+"/oauth2/authorize?"+params.Encode(), http.StatusFound)
}

func (a *App) handleCallback(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(cookiePKCE)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	verifier, expectedState, err := verifyPKCE(c.Value, a.cfg.SecretKey)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	if r.URL.Query().Get("state") != expectedState {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	accessToken, refreshToken, err := a.exchangeCode(code, verifier)
	if err != nil {
		http.Error(w, fmt.Sprintf("Autentisering feilet: %v", err), http.StatusBadGateway)
		return
	}

	// Clear PKCE cookie
	http.SetCookie(w, &http.Cookie{
		Name:   cookiePKCE,
		Value:  "",
		Path:   "/callback",
		MaxAge: -1,
	})

	a.setTokenCookies(w, accessToken, refreshToken)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	clearCookie(w, cookieAccess, "/", a.cfg.Secure)
	clearCookie(w, cookieRefresh, "/", a.cfg.Secure)
	http.Redirect(w, r, "/login", http.StatusFound)
}

// exchangeCode exchanges a PKCE authorization code for tokens with FusionAuth.
func (a *App) exchangeCode(code, verifier string) (accessToken, refreshToken string, err error) {
	params := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {a.cfg.ClientID},
		"code":          {code},
		"redirect_uri":  {a.cfg.AppURL + "/callback"},
		"code_verifier": {verifier},
		"scope":         {"openid offline_access"},
	}
	resp, err := http.PostForm(a.cfg.FusionAuthInternalURL+"/oauth2/token", params)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("FusionAuth svarte med %d", resp.StatusCode)
	}

	var result struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", "", err
	}
	if result.AccessToken == "" || result.RefreshToken == "" {
		return "", "", fmt.Errorf("manglende tokens i svar fra FusionAuth")
	}
	return result.AccessToken, result.RefreshToken, nil
}

// doRefresh exchanges a refresh token for new tokens with FusionAuth.
func (a *App) doRefresh(refreshToken string) (accessToken, newRefresh string, err error) {
	params := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {a.cfg.ClientID},
		"refresh_token": {refreshToken},
	}
	resp, err := http.PostForm(a.cfg.FusionAuthInternalURL+"/oauth2/token", params)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("refresh feilet med %d", resp.StatusCode)
	}

	var result struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", "", err
	}
	if result.AccessToken == "" {
		return "", "", fmt.Errorf("manglende access_token i refresh-svar")
	}
	return result.AccessToken, result.RefreshToken, nil
}

// getAccessToken retrieves a valid access token from the request cookies,
// refreshing silently if the access token is missing or near expiry.
// Returns ("", false) if authentication is not possible — caller must redirect to login.
func (a *App) getAccessToken(w http.ResponseWriter, r *http.Request) (string, bool) {
	// Try the access cookie first
	if c, err := r.Cookie(cookieAccess); err == nil {
		if token, err := decryptToken(c.Value, a.cfg.SecretKey); err == nil {
			if exp, err := jwtExpiry(token); err == nil && time.Until(exp) > 30*time.Second {
				return token, true
			}
		}
	}

	// Fall back to refresh
	rc, err := r.Cookie(cookieRefresh)
	if err != nil {
		return "", false
	}

	newAccess, newRefresh, err := a.doRefresh(rc.Value)
	if err != nil {
		clearCookie(w, cookieAccess, "/", a.cfg.Secure)
		clearCookie(w, cookieRefresh, "/", a.cfg.Secure)
		return "", false
	}

	a.setTokenCookies(w, newAccess, newRefresh)
	return newAccess, true
}

func (a *App) setTokenCookies(w http.ResponseWriter, accessToken, refreshToken string) {
	if enc, err := encryptToken(accessToken, a.cfg.SecretKey); err == nil {
		http.SetCookie(w, &http.Cookie{
			Name:     cookieAccess,
			Value:    enc,
			Path:     "/",
			HttpOnly: true,
			Secure:   a.cfg.Secure,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   3600,
		})
	}
	if refreshToken != "" {
		http.SetCookie(w, &http.Cookie{
			Name:     cookieRefresh,
			Value:    refreshToken,
			Path:     "/",
			HttpOnly: true,
			Secure:   a.cfg.Secure,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   60 * 60 * 24 * 30,
		})
	}
}

func clearCookie(w http.ResponseWriter, name, path string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     path,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// redirectToLogin sends a login redirect, using HX-Redirect for HTMX requests.
func redirectToLogin(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", "/login")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}
