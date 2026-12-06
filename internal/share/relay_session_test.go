package share

import (
	"errors"
	"net"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/tigerroarm/ttybeam/internal/protocol"
)

func TestEnqueueMessageBackpressure(t *testing.T) {
	t.Parallel()

	session := newHostSession(Config{}, protocol.Material{}, nil, 0, 0, "")
	for index := 0; index < outboundQueueCapacity; index++ {
		if err := session.enqueueMessage(websocket.BinaryMessage, []byte{1}); err != nil {
			t.Fatalf("enqueue %d: %v", index, err)
		}
	}
	if err := session.enqueueMessage(websocket.BinaryMessage, []byte{1}); !errors.Is(err, errOutboundBackpressure) {
		t.Fatalf("full queue error = %v, want %v", err, errOutboundBackpressure)
	}
}

func TestEnqueueMessageAfterClose(t *testing.T) {
	t.Parallel()

	session := newHostSession(Config{}, protocol.Material{}, nil, 0, 0, "")
	session.close()
	if err := session.enqueueMessage(websocket.BinaryMessage, []byte{1}); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("closed queue error = %v, want %v", err, net.ErrClosed)
	}
}
