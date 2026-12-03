package connection

import (
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/message"
)

const (
	ClientDisconnectID   = 1
	ClientDisconnectSize = 2
	ServerDisconnectID   = 2
)

type DisconnectType byte

const (
	Disconnect DisconnectType = iota
	Crash
)

type ClientDisconnectReason byte

const (
	PlayerLeave ClientDisconnectReason = iota
	PlayerAbort
	UserLeave
	ClientCrash
)

type ClientDisconnect struct {
	Reason ClientDisconnectReason
	Type   DisconnectType
}

func (*ClientDisconnect) ID() uint32 { return ClientDisconnectID }

func (p *ClientDisconnect) Serialize() ([]byte, error) {
	if p.Reason > ClientCrash || p.Type > Crash {
		return nil, fmt.Errorf("invalid ClientDisconnect reason or type")
	}
	return []byte{byte(p.Reason), byte(p.Type)}, nil
}

func (*ClientDisconnect) Deserialize(payload []byte) (packet.Packet, error) {
	if len(payload) != ClientDisconnectSize {
		return nil, fmt.Errorf("ClientDisconnect payload must have %d bytes", ClientDisconnectSize)
	}
	reason, kind := ClientDisconnectReason(payload[0]), DisconnectType(payload[1])
	if reason > ClientCrash || kind > Crash {
		return nil, fmt.Errorf("invalid ClientDisconnect reason or type")
	}
	return &ClientDisconnect{Reason: reason, Type: kind}, nil
}

type ServerDisconnect struct {
	Reason *message.FormattedMessage
	Type   DisconnectType
}

func (*ServerDisconnect) ID() uint32 { return ServerDisconnectID }

func (p *ServerDisconnect) Serialize() ([]byte, error) {
	if p.Type > Crash {
		return nil, fmt.Errorf("invalid ServerDisconnect type %d", p.Type)
	}
	header := []byte{0, byte(p.Type)}
	if p.Reason == nil {
		return header, nil
	}
	header[0] = 1
	return p.Reason.AppendTo(header)
}

func (*ServerDisconnect) Deserialize(payload []byte) (packet.Packet, error) {
	if len(payload) < 2 {
		return nil, fmt.Errorf("truncated ServerDisconnect payload")
	}
	kind := DisconnectType(payload[1])
	if kind > Crash {
		return nil, fmt.Errorf("invalid ServerDisconnect type %d", kind)
	}
	p := &ServerDisconnect{Type: kind}
	consumed := 2
	if payload[0]&1 != 0 {
		reason, n, err := message.Decode(payload[2:])
		if err != nil {
			return nil, fmt.Errorf("ServerDisconnect reason: %w", err)
		}
		p.Reason = reason
		consumed += n
	}
	if consumed != len(payload) {
		return nil, fmt.Errorf("ServerDisconnect payload has %d trailing bytes", len(payload)-consumed)
	}
	return p, nil
}
