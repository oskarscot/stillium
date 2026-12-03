package auth

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	ConnectID      = 0
	ConnectMinSize = 46
	ConnectMaxSize = 38056
)

type ClientType byte

const (
	ClientTypeGame ClientType = iota
	ClientTypeEditor
)

type HostAddress struct {
	Host string
	Port uint16
}

type Connect struct {
	Crc            uint32
	BuildNumber    uint32
	ClientVersion  string
	ClientType     ClientType
	IdentityToken  *string
	Language       string
	ReferralData   []byte
	ReferralSource *HostAddress
}

func (*Connect) ID() uint32 { return ConnectID }

func (p *Connect) Serialize() ([]byte, error) {
	if len(p.ClientVersion) > 20 || !ascii(p.ClientVersion) || bytes.IndexByte([]byte(p.ClientVersion), 0) >= 0 {
		return nil, fmt.Errorf("invalid ClientVersion: expected up to 20 ASCII bytes without NUL")
	}
	if p.ClientType > ClientTypeEditor {
		return nil, fmt.Errorf("invalid ClientType %d", p.ClientType)
	}
	if !ascii(p.Language) {
		return nil, fmt.Errorf("Language must be ASCII")
	}
	w := wire.NewWriter(ConnectMinSize)
	binary.LittleEndian.PutUint32(w.Data[1:5], p.Crc)
	binary.LittleEndian.PutUint32(w.Data[5:9], p.BuildNumber)
	copy(w.Data[9:29], p.ClientVersion)
	w.Data[29] = byte(p.ClientType)

	if err := w.OptionalString(30, 0, 8192, "IdentityToken", p.IdentityToken); err != nil {
		return nil, err
	}
	w.Field(34, -1, true)
	if err := w.String(p.Language, 100, "Language"); err != nil {
		return nil, err
	}
	w.Field(38, 1, p.ReferralData != nil)
	if p.ReferralData != nil {
		if err := w.Bytes(p.ReferralData, 4096, "ReferralData"); err != nil {
			return nil, err
		}
	}
	w.Field(42, 2, p.ReferralSource != nil)
	if p.ReferralSource != nil {
		w.Data = binary.LittleEndian.AppendUint16(w.Data, p.ReferralSource.Port)
		if err := w.String(p.ReferralSource.Host, 256, "ReferralSource.Host"); err != nil {
			return nil, err
		}
	}
	return w.Data, nil
}

func (*Connect) Deserialize(payload []byte) (packet.Packet, error) {
	if len(payload) > ConnectMaxSize {
		return nil, fmt.Errorf("Connect payload exceeds %d bytes", ConnectMaxSize)
	}
	r, err := wire.NewReader(payload, ConnectMinSize)
	if err != nil {
		return nil, err
	}
	version, _, _ := bytes.Cut(payload[9:29], []byte{0})
	clientType := ClientType(payload[29])
	if !ascii(string(version)) || clientType > ClientTypeEditor {
		return nil, fmt.Errorf("invalid ClientVersion or ClientType")
	}
	p := &Connect{
		Crc:           binary.LittleEndian.Uint32(payload[1:5]),
		BuildNumber:   binary.LittleEndian.Uint32(payload[5:9]),
		ClientVersion: string(version),
		ClientType:    clientType,
	}
	p.IdentityToken, err = r.OptionalString(30, 0, 8192, "IdentityToken")
	if err != nil {
		return nil, err
	}
	if _, err := r.Field(34, -1, "Language"); err != nil {
		return nil, err
	}
	p.Language, err = r.String(100, "Language")
	if err != nil {
		return nil, err
	}
	if !ascii(p.Language) {
		return nil, fmt.Errorf("Language must be ASCII")
	}
	p.ReferralData, err = readOptionalBytes(r, 38, 1, 4096, "ReferralData")
	if err != nil {
		return nil, err
	}
	present, err := r.Field(42, 2, "ReferralSource")
	if err != nil {
		return nil, err
	}
	if present {
		port, err := r.Take(2, "ReferralSource.Port")
		if err != nil {
			return nil, err
		}
		host, err := r.String(256, "ReferralSource.Host")
		if err != nil {
			return nil, err
		}
		p.ReferralSource = &HostAddress{Host: host, Port: binary.LittleEndian.Uint16(port)}
	}
	if err := r.Finish(); err != nil {
		return nil, err
	}
	return p, nil
}

func ascii(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] > 127 {
			return false
		}
	}
	return true
}
