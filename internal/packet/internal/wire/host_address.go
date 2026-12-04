package wire

import (
	"encoding/binary"

	"github.com/oskarscot/stillium/internal/packet"
)

const maxHostLength = 256

func (w *Writer) HostAddress(addr *packet.HostAddress, name string) error {
	w.Data = binary.LittleEndian.AppendUint16(w.Data, addr.Port)
	return w.String(addr.Host, maxHostLength, name+".Host")
}

func (r *Reader) HostAddress(name string) (*packet.HostAddress, error) {
	port, err := r.Take(2, name+".Port")
	if err != nil {
		return nil, err
	}
	host, err := r.String(maxHostLength, name+".Host")
	if err != nil {
		return nil, err
	}
	return &packet.HostAddress{Host: host, Port: binary.LittleEndian.Uint16(port)}, nil
}
