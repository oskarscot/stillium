package server

import (
	"github.com/oskarscot/stillium/internal/auth"
	"github.com/quic-go/quic-go"
)

type player struct {
	*clientConn
	auth.PlayerIdentity
	world           *playerWorld
	chunks          *quic.SendStream
	setupAssetsSent bool
}
