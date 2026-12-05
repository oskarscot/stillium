package auth

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

const (
	HytaleDeviceAuth  = "https://oauth.accounts.hytale.com/oauth2/device/auth"
	HytaleAuthToken   = "https://oauth.accounts.hytale.com/oauth2/token"
	HytaleGetProfiles = "https://account-data.hytale.com/my-account/get-profiles"

	oauthClientID = "hytale-server"
)

var hytaleHTTPClient = &http.Client{Timeout: 10 * time.Second}

func AuthenticateServer(ctx context.Context, logger *zerolog.Logger) (*ServerSessionConfig, error) {
	login, err := LoadPersistedLogin()
	switch {
	case err == nil:
		return refreshLogin(ctx, login)
	case errors.Is(err, fs.ErrNotExist):
		return authorizeDevice(ctx, logger)
	default:
		return nil, err
	}
}

func refreshLogin(ctx context.Context, login PersistedServerSession) (*ServerSessionConfig, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {login.RefreshToken},
	}
	reply, status, err := requestDeviceTokens(ctx, form)
	if err != nil {
		return nil, fmt.Errorf("refresh OAuth token: %w", err)
	}
	if status != http.StatusOK || reply.Error != "" || reply.AccessToken == "" {
		return nil, fmt.Errorf("refresh OAuth token: unexpected response (HTTP %d)", status)
	}
	if reply.RefreshToken != "" {
		login.RefreshToken = reply.RefreshToken
	}
	return startSession(ctx, login, reply.AccessToken)
}

func authorizeDevice(ctx context.Context, logger *zerolog.Logger) (*ServerSessionConfig, error) {
	device, err := requestDeviceCode(ctx)
	if err != nil {
		return nil, err
	}
	tokens, err := exchangeDeviceCode(ctx, device, logger)
	if err != nil {
		return nil, fmt.Errorf("exchange device code: %w", err)
	}

	profiles, err := retrieveProfiles(ctx, tokens.AccessToken)
	if err != nil {
		return nil, err
	}
	profile, err := selectProfile(profiles.Profiles, os.Stdin, os.Stderr)
	if err != nil {
		return nil, err
	}
	login := PersistedServerSession{RefreshToken: tokens.RefreshToken, Profile: profile.UUID}
	return startSession(ctx, login, tokens.AccessToken)
}

func startSession(ctx context.Context, login PersistedServerSession, accessToken string) (*ServerSessionConfig, error) {
	if err := SaveServerSession(login); err != nil {
		return nil, err
	}
	session, err := CreateNewSession(ctx, accessToken, login.Profile)
	if err != nil {
		return nil, err
	}
	return NewSessionConfig(session), nil
}

func postOAuthForm(ctx context.Context, endpoint string, form url.Values) (*http.Response, error) {
	form.Set("client_id", oauthClientID)
	body := strings.NewReader(form.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("build OAuth request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return hytaleHTTPClient.Do(req)
}

func requestDeviceCode(ctx context.Context) (DeviceAuthResponse, error) {
	response, err := postOAuthForm(ctx, HytaleDeviceAuth, url.Values{"scope": {"openid offline auth:server"}})
	if err != nil {
		return DeviceAuthResponse{}, fmt.Errorf("request device code: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return DeviceAuthResponse{}, fmt.Errorf("request device code: HTTP %d", response.StatusCode)
	}
	var reply DeviceAuthResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAuthResponseSize)).Decode(&reply); err != nil {
		return DeviceAuthResponse{}, fmt.Errorf("decode device code response: %w", err)
	}
	return reply, nil
}

func requestDeviceTokens(ctx context.Context, form url.Values) (DeviceAuthTokenResponse, int, error) {
	response, err := postOAuthForm(ctx, HytaleAuthToken, form)
	if err != nil {
		return DeviceAuthTokenResponse{}, 0, err
	}
	defer response.Body.Close()

	var reply DeviceAuthTokenResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAuthResponseSize)).Decode(&reply); err != nil {
		return DeviceAuthTokenResponse{}, response.StatusCode, fmt.Errorf("decode OAuth token response: %w", err)
	}
	return reply, response.StatusCode, nil
}

func exchangeDeviceCode(ctx context.Context, device DeviceAuthResponse, logger *zerolog.Logger) (DeviceAuthTokenExchangeResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(device.ExpiresIn)*time.Second)
	defer cancel()

	interval := time.Duration(device.Interval) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}

	logger.Info().Str("url", device.VerificationUriComplete).Msg("complete authorisation flow")
	form := url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"device_code": {device.DeviceCode},
	}
	timer := time.NewTimer(interval)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return DeviceAuthTokenExchangeResponse{}, ctx.Err()
		case <-timer.C:
		}

		reply, status, err := requestDeviceTokens(ctx, form)
		if err != nil {
			if ctx.Err() != nil {
				return DeviceAuthTokenExchangeResponse{}, ctx.Err()
			}
			return DeviceAuthTokenExchangeResponse{}, err
		}
		switch reply.Error {
		case "authorization_pending":
			timer.Reset(interval)
			continue
		case "":
			if status == http.StatusOK && reply.AccessToken != "" && reply.RefreshToken != "" {
				return reply.DeviceAuthTokenExchangeResponse, nil
			}
		}
		return DeviceAuthTokenExchangeResponse{}, fmt.Errorf("device login failed (HTTP %d)", status)
	}
}

func retrieveProfiles(ctx context.Context, token string) (HytaleProfileResponse, error) {
	var reply HytaleProfileResponse
	if err := requestJSON(ctx, hytaleHTTPClient, http.MethodGet, HytaleGetProfiles, token, nil, &reply); err != nil {
		return HytaleProfileResponse{}, fmt.Errorf("retrieve profiles: %w", err)
	}
	return reply, nil
}

func selectProfile(profiles []HytaleProfile, input io.Reader, output io.Writer) (HytaleProfile, error) {
	if len(profiles) == 0 {
		return HytaleProfile{}, errors.New("no Hytale profiles available")
	}
	if _, err := fmt.Fprintln(output, "Select profile to authenticate with"); err != nil {
		return HytaleProfile{}, fmt.Errorf("write profile prompt: %w", err)
	}
	for index, profile := range profiles {
		if _, err := fmt.Fprintf(output, "%d. %s (%s)\n", index, profile.Username, profile.UUID); err != nil {
			return HytaleProfile{}, fmt.Errorf("write profile choice: %w", err)
		}
	}

	scanner := bufio.NewScanner(input)
	for {
		if _, err := fmt.Fprint(output, "Profile: "); err != nil {
			return HytaleProfile{}, fmt.Errorf("write profile prompt: %w", err)
		}
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return HytaleProfile{}, fmt.Errorf("read profile selection: %w", err)
			}
			return HytaleProfile{}, errors.New("no profile selected")
		}

		index, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
		if err == nil && index >= 0 && index < len(profiles) {
			return profiles[index], nil
		}
		if _, err := fmt.Fprintf(output, "Enter a profile number from 0 to %d\n", len(profiles)-1); err != nil {
			return HytaleProfile{}, fmt.Errorf("write profile prompt: %w", err)
		}
	}
}
