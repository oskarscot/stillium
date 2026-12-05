package server

import (
	"context"
	"sync"
	"time"

	"github.com/oskarscot/stillium/internal/packet/world"
	"github.com/rs/zerolog"
)

const worldTicksPerSecond = 30
const worldTickInterval = time.Second / worldTicksPerSecond

type pendingMovement struct {
	done      <-chan struct{}
	transform Transform
}

type worldTickLoop struct {
	mu        sync.Mutex
	movements map[*player]pendingMovement
}

func (loop *worldTickLoop) recordMovement(ctx context.Context, p *player, movement *world.ClientMovement) {
	if movement.AbsolutePosition == nil {
		return
	}
	loop.mu.Lock()
	loop.movements[p] = pendingMovement{
		done:      ctx.Done(),
		transform: Transform{Position: *movement.AbsolutePosition, onGround: movement.OnGround},
	}
	loop.mu.Unlock()
}

func (loop *worldTickLoop) removePlayer(p *player) {
	loop.mu.Lock()
	delete(loop.movements, p)
	loop.mu.Unlock()
}

func (loop *worldTickLoop) run(ctx context.Context, logger *zerolog.Logger) {
	ticker := time.NewTicker(worldTickInterval)
	defer ticker.Stop()

	batch := make(map[*player]pendingMovement)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// give the connection handlers a fresh buffer while applying this tick's updates
			loop.mu.Lock()
			batch, loop.movements = loop.movements, batch
			loop.mu.Unlock()

			for p, movement := range batch {
				transform := movement.transform
				select {
				case <-movement.done:
					continue
				default:
				}
				if p.transform == transform {
					continue
				}

				p.transform = transform
				if event := logger.Trace(); event.Enabled() {
					event.Str("username", p.Username).
						Str("world", p.world.id.String()).
						Float64("x", transform.X).
						Float64("y", transform.Y).
						Float64("z", transform.Z).
						Bool("onGround", transform.onGround).
						Msg("player moving")
				}
			}
			clear(batch)
		}
	}
}
