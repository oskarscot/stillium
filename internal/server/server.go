package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"sync"

	playerauth "github.com/oskarscot/stillium/internal/auth"
	"github.com/oskarscot/stillium/internal/config"
	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/world"
	"github.com/oskarscot/stillium/internal/util"
	"github.com/quic-go/quic-go"
	"github.com/rs/zerolog"
)

const (
	Crc         int = 3908406161
	BuildNumber int = 258
)

type Server struct {
	logger             *zerolog.Logger
	cfg                config.ServerConfig
	packetRegistry     *packet.Registry
	commonAssets       *commonAssetArchive
	defaultPlayerModel world.PlayerModel
	worldTemplate      *worldTemplate
	worldTicks         worldTickLoop
	session            *playerauth.ServerSessionConfig
	playerAuth         *playerauth.PlayerAuthenticator
}

func NewServer(cfg *config.ServerConfig, session *playerauth.ServerSessionConfig, logger *zerolog.Logger) *Server {
	return &Server{
		logger:         logger,
		cfg:            *cfg,
		packetRegistry: newPacketRegistry(),
		worldTicks:     worldTickLoop{movements: make(map[*player]pendingMovement)},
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

	s.defaultPlayerModel, err = loadPlayerModel(commonAssets)
	if err != nil {
		return err
	}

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
	s.logger.Info().Msg(fmt.Sprintf("server listening on %v", listener.Addr()))
	return s.serveConnections(ctx, listener, cert.Fingerprint)
}

func (s *Server) serveConnections(ctx context.Context, listener *quic.Listener, serverFingerprint string) error {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() {
		cancel()
		listener.Close()
		workers.Wait()
	}()
	workers.Go(func() { s.worldTicks.run(ctx, s.logger) })

	for ctx.Err() == nil {
		conn, err := listener.Accept(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}

		workers.Go(func() {
			client := &clientConn{conn: conn, server: s, serverFingerprint: serverFingerprint}
			err := client.run(ctx)
			if err == nil || ctx.Err() != nil || errors.Is(err, io.EOF) {
				return
			}
			var closeErr *quic.ApplicationError
			if errors.As(err, &closeErr) && closeErr.Remote && closeErr.ErrorCode == 0 {
				return
			}
			s.logger.Error().Err(err).Str("address", conn.RemoteAddr().String()).Msg("connection error")
		})
	}
	return nil
}
