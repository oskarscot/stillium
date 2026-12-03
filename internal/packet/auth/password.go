package auth

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	PasswordResponseID      = 15
	PasswordResponseMinSize = 1
	PasswordResponseMaxSize = 70
	PasswordAcceptedID      = 16
	PasswordRejectedID      = 17
)

type PasswordResponse struct {
	Hash []byte
}

func (*PasswordResponse) ID() uint32 { return PasswordResponseID }

func (p *PasswordResponse) Serialize() ([]byte, error) {
	return writePasswordBytes(wire.NewWriter(1), p.Hash, "Hash")
}

func (*PasswordResponse) Deserialize(payload []byte) (packet.Packet, error) {
	r, err := wire.NewReader(payload, 1)
	if err != nil {
		return nil, err
	}
	hash, err := readPasswordBytes(r, "Hash")
	if err != nil {
		return nil, err
	}
	return &PasswordResponse{Hash: hash}, nil
}

type PasswordAccepted struct{}

func (*PasswordAccepted) ID() uint32                 { return PasswordAcceptedID }
func (*PasswordAccepted) Serialize() ([]byte, error) { return []byte{}, nil }

func (*PasswordAccepted) Deserialize(payload []byte) (packet.Packet, error) {
	if len(payload) != 0 {
		return nil, fmt.Errorf("PasswordAccepted payload must be empty")
	}
	return &PasswordAccepted{}, nil
}

type PasswordRejected struct {
	NewChallenge      []byte
	AttemptsRemaining int32
}

func (*PasswordRejected) ID() uint32 { return PasswordRejectedID }

func (p *PasswordRejected) Serialize() ([]byte, error) {
	w := wire.NewWriter(5)
	binary.LittleEndian.PutUint32(w.Data[1:5], uint32(p.AttemptsRemaining))
	return writePasswordBytes(w, p.NewChallenge, "NewChallenge")
}

func (*PasswordRejected) Deserialize(payload []byte) (packet.Packet, error) {
	r, err := wire.NewReader(payload, 5)
	if err != nil {
		return nil, err
	}
	challenge, err := readPasswordBytes(r, "NewChallenge")
	if err != nil {
		return nil, err
	}
	return &PasswordRejected{
		NewChallenge:      challenge,
		AttemptsRemaining: int32(binary.LittleEndian.Uint32(payload[1:5])),
	}, nil
}

func writePasswordBytes(w *wire.Writer, value []byte, name string) ([]byte, error) {
	if value != nil {
		w.Data[0] = 1
		if err := w.Bytes(value, maxChallengeLength, name); err != nil {
			return nil, err
		}
	}
	return w.Data, nil
}

func readPasswordBytes(r *wire.Reader, name string) ([]byte, error) {
	var value []byte
	if r.Data[0]&1 != 0 {
		var err error
		value, err = r.Bytes(maxChallengeLength, name)
		if err != nil {
			return nil, err
		}
	}
	if err := r.Finish(); err != nil {
		return nil, err
	}
	return bytes.Clone(value), nil
}
