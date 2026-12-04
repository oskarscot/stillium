package server

import "github.com/oskarscot/stillium/internal/auth"

type player struct {
	*clientConn
	auth.PlayerIdentity
}
