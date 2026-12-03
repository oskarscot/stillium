package auth

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

const (
	HytaleDeviceAuth  string = "https://oauth.accounts.hytale.com/oauth2/device/auth"
	HytaleAuthToken   string = "https://oauth.accounts.hytale.com/oauth2/token"
	HytaleGetProfiles string = "https://account-data.hytale.com/my-account/get-profiles"
	HytaleNewSession  string = "https://sessions.hytale.com/game-session/new"
)

var (
	hytaleHTTPClient = &http.Client{
		Timeout: 10 * time.Second,
	}

	logger = zerolog.New(zerolog.ConsoleWriter{
		Out:        os.Stdout,
		TimeFormat: time.RFC3339,
	}).With().Timestamp().Logger()
)

func AuthenticateServer(ctx context.Context) (*ServerSessionConfig, error) {
	login, err := LoadPersistedLogin()
	if err != nil {
		return authorizeDevice(ctx)
	}

	return refreshToken(ctx, login)
}

func refreshToken(ctx context.Context, s PersistedServerSession) (*ServerSessionConfig, error) {
	form := url.Values{}
	form.Set("client_id", "hytale-server")
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", s.RefreshToken)

	request, err := http.NewRequestWithContext(
		ctx,
		"POST",
		HytaleAuthToken,
		strings.NewReader(form.Encode()),
	)

	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := hytaleHTTPClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("failed to refresh token: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("refresh token returned %v", response.StatusCode)
	}

	var reply DeviceAuthTokenExchangeResponse
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		return nil, fmt.Errorf("failed to parse token refresh reply: %w", err)
	}

	session, err := CreateNewSession(ctx, reply.AccessToken, s.Profile)
	if err != nil {
		return nil, err
	}

	SaveServerSession(PersistedServerSession{
		RefreshToken: reply.RefreshToken,
		Profile:      s.Profile,
	})

	config := NewSessionConfig(session)

	return config, nil
}

func authorizeDevice(ctx context.Context) (*ServerSessionConfig, error) {
	form := url.Values{}
	form.Set("client_id", "hytale-server")
	form.Set("scope", "openid offline auth:server")

	request, err := http.NewRequestWithContext(
		ctx,
		"POST",
		HytaleDeviceAuth,
		strings.NewReader(form.Encode()),
	)

	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := hytaleHTTPClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("unable to make auth request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("device auth returned %v", response.StatusCode)
	}

	var body DeviceAuthResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode device auth response: %w", err)
	}

	authResponse, err := exchangeDeviceCode(ctx, body)
	if err != nil {
		return nil, fmt.Errorf("failed to exchange device code for auth token: %w", err)
	}

	logger.Info().Msg("authenticated successfully!")

	profileResponse, err := retrieveProfiles(ctx, authResponse.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve profiles: %w", err)
	}

	selected, err := selectProfile(profileResponse.Profiles)

	if err := SaveServerSession(PersistedServerSession{
		RefreshToken: authResponse.RefreshToken,
		Profile:      selected.UUID,
	}); err != nil {
		return nil, fmt.Errorf("unable to save server session: %w", err)
	}

	session, err := CreateNewSession(ctx, authResponse.AccessToken, selected.UUID)
	if err != nil {
		return nil, err
	}

	config := NewSessionConfig(session)

	return config, nil
}

func exchangeDeviceCode(ctx context.Context, r DeviceAuthResponse) (DeviceAuthTokenExchangeResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(r.ExpiresIn)*time.Second)
	defer cancel()

	interval := time.Duration(r.Interval) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}

	logger.Info().Str("url", r.VerificationUriComplete).Msg("complete authorisation flow")

	for {
		select {
		case <-ctx.Done():
			return DeviceAuthTokenExchangeResponse{}, ctx.Err()
		case <-time.After(interval):
		}

		reply, err := authroizeDeviceCode(ctx, r.DeviceCode)
		if err != nil {
			if ctx.Err() != nil {
				return DeviceAuthTokenExchangeResponse{}, ctx.Err()
			}
			return DeviceAuthTokenExchangeResponse{}, err
		}

		switch reply.Error {
		case "":
			return reply.DeviceAuthTokenExchangeResponse, nil
		case "authorization_pending":
			continue
		default:
			return DeviceAuthTokenExchangeResponse{}, fmt.Errorf("device login failed")
		}
	}
}

func authroizeDeviceCode(ctx context.Context, code string) (DeviceAuthTokenResponse, error) {
	form := url.Values{}
	form.Set("client_id", "hytale-server")
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")
	form.Set("device_code", code)

	request, err := http.NewRequestWithContext(
		ctx,
		"POST",
		HytaleAuthToken,
		strings.NewReader(form.Encode()),
	)

	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := hytaleHTTPClient.Do(request)
	if err != nil {
		return DeviceAuthTokenResponse{}, fmt.Errorf("unable to make auth request: %w", err)
	}
	defer response.Body.Close()

	var reply DeviceAuthTokenResponse
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		return DeviceAuthTokenResponse{}, fmt.Errorf("unbale to parse reply: %w", err)
	}

	if reply.Error != "" {
		return reply, nil
	}

	if response.StatusCode != http.StatusOK || reply.AccessToken == "" || reply.RefreshToken == "" {
		return DeviceAuthTokenResponse{}, fmt.Errorf("token exchanged returnes %s without a valid token", response.Status)
	}

	return reply, nil
}

func retrieveProfiles(ctx context.Context, token string) (HytaleProfileResponse, error) {
	request, err := http.NewRequestWithContext(
		ctx,
		"GET",
		HytaleGetProfiles,
		nil,
	)

	request.Header.Add("Authorization", "Bearer "+token)
	request.Header.Add("Content-Type", "application/json")

	response, err := hytaleHTTPClient.Do(request)
	if err != nil {
		return HytaleProfileResponse{}, fmt.Errorf("unable to fetch hytale profiles: %w", err)
	}
	defer response.Body.Close()

	var reply HytaleProfileResponse
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		return HytaleProfileResponse{}, fmt.Errorf("unable to parse response: %w", err)
	}

	return reply, nil
}

func selectProfile(profiles []HytaleProfile) (HytaleProfile, error) {
	logger.Info().Msg("select profile to authenticate with:")
	for index, profile := range profiles {
		logger.Info().Str("username", profile.Username).Str("uuid", profile.UUID).Msg(fmt.Sprintf("Profile #%d", index))
	}

	reader := bufio.NewReader(os.Stdin)

	for {
		fmt.Print("Profile: ")
		input, err := reader.ReadString('\n')
		if err != nil {
			logger.Err(err).Msg("error whilst reading input")
			return HytaleProfile{}, err
		}

		index, err := strconv.Atoi(strings.TrimSpace(input))
		if err != nil {
			logger.Error().Msg("input is not a number!")
			continue
		}

		if index < 0 || index > len(profiles) {
			logger.Error().Msg("profile index out of bounds")
			continue
		}

		profile := profiles[index]
		logger.Info().Str("username", profile.Username).Str("uuid", profile.UUID).Msg("Selected profile")
		return profiles[index], nil
	}
}
