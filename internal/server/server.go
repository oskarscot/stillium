package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	playerauth "github.com/oskarscot/stillium/internal/auth"
	"github.com/oskarscot/stillium/internal/config"
	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/auth"
	"github.com/oskarscot/stillium/internal/packet/connection"
	"github.com/oskarscot/stillium/internal/packet/interaction"
	"github.com/oskarscot/stillium/internal/packet/setup"
	"github.com/oskarscot/stillium/internal/packet/world"
	"github.com/oskarscot/stillium/internal/util"
	"github.com/quic-go/quic-go"
	"github.com/rs/zerolog"
)

const (
	Crc         int = 3908406161
	BuildNumber int = 258

	loginTimeout = 30 * time.Second

	// bound memory use for incoming compressed asset lists
	requestAssetsLimit = 32 << 20
)

var (
	logger zerolog.Logger = zerolog.New(zerolog.ConsoleWriter{
		Out:        os.Stdout,
		TimeFormat: time.RFC3339,
	}).With().Timestamp().Logger()
)

type Server struct {
	logger         *zerolog.Logger
	cfg            config.ServerConfig
	packetRegistry *packet.Registry
	commonAssets   *commonAssetArchive
	worldTemplate  *worldTemplate
	session        *playerauth.ServerSessionConfig
	playerAuth     *playerauth.PlayerAuthenticator
}

func NewServer(cfg *config.ServerConfig, session *playerauth.ServerSessionConfig) *Server {
	registry := packet.NewRegistry()
	registry.RegisterPacket(auth.ConnectID, auth.ConnectMinSize, auth.ConnectMaxSize, (&auth.Connect{}).Deserialize)
	registry.RegisterPacket(auth.AuthTokenID, auth.TokenPacketMinSize, auth.AuthTokenMaxSize, (&auth.AuthToken{}).Deserialize)
	registry.RegisterPacket(auth.PasswordResponseID, auth.PasswordResponseMinSize, auth.PasswordResponseMaxSize, (&auth.PasswordResponse{}).Deserialize)
	registry.RegisterPacket(connection.ClientDisconnectID, connection.ClientDisconnectSize, connection.ClientDisconnectSize, (&connection.ClientDisconnect{}).Deserialize)
	registry.RegisterPacket(setup.RequestAssetsID, setup.RequestAssetsMinSize, requestAssetsLimit, func(payload []byte) (packet.Packet, error) {
		return setup.DecodeRequestAssets(payload, requestAssetsLimit)
	})
	registry.RegisterPacket(setup.ViewRadiusID, setup.ViewRadiusSize, setup.ViewRadiusSize, (&setup.ViewRadius{}).Deserialize)
	registry.RegisterPacket(setup.SetupFinalizeID, setup.SetupFinalizeSize, setup.SetupFinalizeSize, (&setup.SetupFinalize{}).Deserialize)

	registry.RegisterPacket(world.ClientReadyID, world.ClientReadySize, world.ClientReadySize, (&world.ClientReady{}).Deserialize)
	registry.RegisterPacket(world.ClientMovementID, world.ClientMovementSize, world.ClientMovementSize, (&world.ClientMovement{}).Deserialize)
	registry.RegisterPacket(world.RequestNoClipID, world.RequestNoClipSize, world.RequestNoClipSize, (packet.Raw{PacketID: world.RequestNoClipID}).Deserialize)
	registry.RegisterPacket(116, 14, 14, (packet.Raw{PacketID: 116}).Deserialize) // packet SyncPlayerPreferences
	registry.RegisterPacket(world.SetActiveSlotID, world.SetActiveSlotSize, world.SetActiveSlotSize, (&world.ActiveSlot{}).Deserialize)
	registry.RegisterPacket(interaction.SyncChainsID, interaction.SyncChainsMinSize, interaction.SyncChainsMaxSize, (&interaction.SyncChains{}).Deserialize)
	registry.RegisterPacket(204, 1, 1, (packet.Raw{PacketID: 204}).Deserialize)    // packet ClientOpenWindow
	registry.RegisterPacket(202, 4, 4, (packet.Raw{PacketID: 202}).Deserialize)    // packet CloseWindow
	registry.RegisterPacket(211, 1, 1026, (packet.Raw{PacketID: 211}).Deserialize) // packet ChatMessage
	registry.RegisterPacket(243, 1, 1, (packet.Raw{PacketID: 243}).Deserialize)    // packet UpdateWorldMapVisible

	return &Server{
		logger:         &logger,
		cfg:            *cfg,
		packetRegistry: registry,
		session:        session,
		playerAuth:     playerauth.NewPlayerAuthenticator(),
	}
}

func (s *Server) ListenAndServe(ctx context.Context) error {
	s.logger.Info().Msg("indexing Assets.zip")
	commonAssets, err := openCommonAssets("Assets.zip")
	if err != nil {
		return err
	}
	defer commonAssets.Close()
	s.commonAssets = commonAssets
	s.logger.Info().Int("files", len(commonAssets.files)).Msg("common assets indexed")

	template, err := loadWorldTemplate(s.cfg.World, commonAssets)
	if err != nil {
		return err
	}
	s.worldTemplate = template
	s.logger.Info().Str("prefab", s.cfg.World.Prefab).Msg("world prefab loaded")

	cert, err := util.NewSelfSignedCertificate()
	if err != nil {
		return err
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{{
			Certificate: [][]byte{cert.Certificate.Raw},
			PrivateKey:  cert.KeyPair,
		}},
		NextProtos: []string{"hytale/3"},
		ClientAuth: tls.RequireAnyClientCert,
	}

	listener, err := quic.ListenAddr(fmt.Sprintf("127.0.0.1:%v", s.cfg.Port), tlsConfig, nil)
	if err != nil {
		return err
	}
	defer listener.Close()

	s.logger.Info().Msg(fmt.Sprintf("server listening on %v", listener.Addr()))

	for {
		conn, err := listener.Accept(ctx)
		if err != nil {
			return err
		}

		go func() {
			if err := s.handleConnection(ctx, conn, cert.Fingerprint); err != nil && ctx.Err() == nil {
				var closeErr *quic.ApplicationError
				if errors.As(err, &closeErr) && closeErr.Remote && closeErr.ErrorCode == 0 {
					s.logger.Trace().Msg(fmt.Sprintf("client closed the connection: %v", conn.RemoteAddr()))
					return
				}
				s.logger.Error().Err(err).Msg(fmt.Sprintf("connection error for %v", conn.RemoteAddr()))
			}
		}()
	}
}

func (s *Server) handleConnection(ctx context.Context, conn *quic.Conn, serverFingerprint string) error {
	defer conn.CloseWithError(0, "")

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopPeerClose := context.AfterFunc(conn.Context(), cancel)
	defer stopPeerClose()

	authCtx, cancelAuth := context.WithTimeout(ctx, loginTimeout)
	defer cancelAuth()

	s.logger.Trace().Msg(fmt.Sprintf("starting new connection from %v", conn.RemoteAddr()))

	stream, err := conn.AcceptStream(authCtx)
	if err != nil {
		return err
	}

	fmt.Printf("client opened stream %v\n", stream.StreamID())

	deadline, _ := authCtx.Deadline()
	if err := stream.SetDeadline(deadline); err != nil {
		return fmt.Errorf("set authentication deadline: %w", err)
	}
	client := &clientConn{
		conn:              conn,
		stream:            stream,
		server:            s,
		serverFingerprint: serverFingerprint,
	}
	client.handler = client.HandshakeHandler

	for {
		var header [8]byte
		if _, err := io.ReadFull(stream, header[:]); err != nil {
			return fmt.Errorf("read packet header: %w", err)
		}

		payloadLength := binary.LittleEndian.Uint32(header[0:4])
		packetID := binary.LittleEndian.Uint32(header[4:8])

		s.logger.Trace().Msg(fmt.Sprintf("packet ID=%d stream id=%d payloadLength=%d", packetID, stream.StreamID(), payloadLength))

		definition, err := s.packetRegistry.GetPacket(packetID)
		if err != nil {
			return fmt.Errorf("packet cannot be handled: %w", err)
		}

		if !client.authenticated {
			switch packetID {
			case setup.RequestAssetsID, setup.ViewRadiusID, setup.SetupFinalizeID:
				return fmt.Errorf("received setup packet %d before authentication", packetID)
			}
		}
		if payloadLength < uint32(definition.MinSize) || payloadLength > uint32(definition.MaxSize) {
			return fmt.Errorf("invalid size for packet: %d", packetID)
		}

		var payload bytes.Buffer
		if _, err := io.CopyN(&payload, stream, int64(payloadLength)); err != nil {
			return fmt.Errorf("read payload: %w", err)
		}

		decoded, err := definition.Decoder(payload.Bytes())
		if err != nil {
			return fmt.Errorf("failed to decode packet %d: %w", packetID, err)
		}

		if disconnect, ok := decoded.(*connection.ClientDisconnect); ok {
			s.logger.Trace().Uint8("reason", uint8(disconnect.Reason)).Uint8("type", uint8(disconnect.Type)).Msg("client disconnected")
			return nil
		}
		handlerCtx := ctx
		if !client.authenticated {
			handlerCtx = authCtx
		}
		if err := client.handler(handlerCtx, decoded); err != nil {
			return err
		}
		if conn.Context().Err() != nil {
			return nil
		}
		if client.authenticated {
			cancelAuth()
		}
	}
}
