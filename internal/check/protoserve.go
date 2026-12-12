package check

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
)

func serveDir(dir string) (baseURL string, stop func() error, err error) {
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, fmt.Errorf("serve prototype: %w", err)
	}
	srv := &http.Server{Handler: http.FileServer(http.Dir(dir))}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	stop = func() error {
		err := srv.Close()
		if serveErr := <-done; !errors.Is(serveErr, http.ErrServerClosed) {
			err = errors.Join(err, serveErr)
		}
		return err
	}
	return "http://" + ln.Addr().String(), stop, nil
}
