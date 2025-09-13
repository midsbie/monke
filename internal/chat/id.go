package chat

import (
	"crypto/rand"
	"time"

	"github.com/oklog/ulid/v2"
)

// TurnID is just an alias for string for readability
type TurnID string

func GenerateTurnID() TurnID {
	t := time.Now()
	id := ulid.MustNew(ulid.Timestamp(t), rand.Reader)
	return TurnID(id.String())
}
