package auth

import "time"

// Represents the json response returned by the /oauth2/device/auth endpoint of the Hytale oauth endpoint
type DeviceAuthResponse struct {
	// Device code is used to authenticate the device against a hytale account
	DeviceCode string `json:"device_code"`

	// Verification code when authenticating the server against a hytale account
	UserCode string `json:"user_code"`

	// Authentication URL excluding the device code
	VerificationUri string `json:"verification_uri"`

	// Authentication URL including the device code
	VerificationUriComplete string `json:"verification_uri_complete"`

	// Expiry time in seconds for the current authentication session
	ExpiresIn int `json:"expires_in"`

	// The polling interval when exchanging device code for a token
	Interval int `json:"interval"`
}

type DeviceAuthTokenResponse struct {
	DeviceAuthTokenExchangeResponse
	Error string `json:"error"`
}

type DeviceAuthTokenExchangeResponse struct {
	AccessToken  string `json:"access_token"`
	IdToken      string `json:"id_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	TokenType    string `json:"token_type"`
}

type HytaleProfileResponse struct {
	Owner    string          `json:"owner"`
	Profiles []HytaleProfile `json:"profiles"`
}

type HytaleProfile struct {
	Username     string    `json:"username"`
	UUID         string    `json:"uuid"`
	Skin         string    `json:"skin"`
	Entitlements []string  `json:"entitlements"`
	CreatedAt    time.Time `json:"createdAt"`
}

type NewSessionRequest struct {
	UUID string `json:"uuid"`
}

type SessionResponse struct {
	ExpiresAt     time.Time `json:"expiresAt"`
	IdentityToken string    `json:"identityToken"`
	SessionToken  string    `json:"sessionToken"`
}

type ServerSessionConfig struct {
	ExpiresAt     time.Time
	Audience      string
	IdentityToken string
	SessionToken  string
}

type SessionJwksResponse struct {
	Keys []HytaleSessionKey `json:"keys"`
}

type HytaleSessionKey struct {
	Alg string `json:"alg"`
	Crv string `json:"crv"`
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Use string `json:"use"`
	X   string `json:"x"`
}
