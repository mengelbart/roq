package integrationtests_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mengelbart/roq"
	"github.com/quic-go/quic-go"
	"github.com/stretchr/testify/require"
)

// When the peer closes the QUIC connection, a blocked ReceiveFlow.Read returns
// and the session reports the peer's error code.
func TestPeerClosesConnection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	l := listen(t)
	defer func() { _ = l.Close() }()

	peerConn := make(chan *quic.Conn, 1)
	go func() {
		conn, err := l.Accept(ctx)
		if err != nil {
			close(peerConn)
			return
		}
		peerConn <- conn
	}()

	receiver := dial(t, ctx, l.Addr().String())
	f, err := receiver.NewReceiveFlow(0)
	require.NoError(t, err)

	readErr := make(chan error, 1)
	go func() {
		_, err := f.Read(make([]byte, 1500))
		readErr <- err
	}()

	conn, ok := <-peerConn
	require.True(t, ok, "accept failed")
	require.NoError(t, conn.CloseWithError(42, "bye"))

	select {
	case err := <-readErr:
		require.Error(t, err)
	case <-ctx.Done():
		t.Fatal("Read still blocked after the peer closed the connection")
	}

	_, err = receiver.NewSendFlow(1)
	var sessErr roq.SessionError
	require.True(t, errors.As(err, &sessErr), "NewSendFlow error = %v, want SessionError", err)
	require.Equal(t, uint64(42), sessErr.Code())
	require.Equal(t, "bye", sessErr.Reason())
	require.NoError(t, receiver.Close())
}
