package server

import (
	"github.com/oskarscot/stillium/internal/auth"
	"github.com/oskarscot/stillium/internal/packet/world"
	"github.com/quic-go/quic-go"
)

type player struct {
	*clientConn
	auth.PlayerIdentity
	world           *playerWorld
	chunks          *quic.SendStream
	setupAssetsSent bool
	skin            *world.PlayerSkin
	hotbarSlot      int32

	transform Transform
}

type Transform struct {
	world.Position
	onGround bool
}
