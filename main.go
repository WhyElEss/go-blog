// Command blog serves a small Markdown blog with an RSS feed and a
// password-protected admin panel. Posts and settings live in one JSON file
// under DATA_DIR; uploaded images, resized on upload, sit in DATA_DIR/images.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
	// Time zones built in, so the image needs no tzdata package (TZ=).
	_ "time/tzdata"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "hashpw":
			runHashpw()
			return
		case "import":
			if err := runImport(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		case "rename-images":
			if err := runRenameImages(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		case "recompress-images":
			if err := runRecompressImages(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		case "make-cards":
			if err := runMakeCards(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		case "merge":
			if err := runMerge(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		}
	}

	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	app, err := newApp(cfg)
	if err != nil {
		log.Fatal(err)
	}

	srv := &http.Server{
		Handler:           app.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		// Uploads of large photos over a slow uplink.
		ReadTimeout:  5 * time.Minute,
		WriteTimeout: 5 * time.Minute,
		IdleTimeout:  120 * time.Second,
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		log.Fatal(err)
	}
	if cfg.BaseURL == "" {
		log.Print("BASE_URL is not set: absolute links take the host from each request")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The sync and the standby check read this line: keep its form.
	log.Printf("blog %s listening on %s, data in %s", version, cfg.Listen, cfg.DataDir)
	// Docker waits 10 s after SIGTERM before it kills the process.
	if err := app.serve(ctx, srv, ln, 8*time.Second); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	log.Print("stopped")
}

// serve answers on ln until ctx ends, then shuts down: it returns once the
// requests in progress have finished (or grace has passed), the Bluesky
// timer has stopped and no announcement is half sent. Returning earlier
// would let the process exit in the middle of a save or right after a
// post went out to Bluesky but before the blog recorded it
// (net/http: "Make sure the program doesn't exit and waits instead for
// Shutdown to return").
func (a *App) serve(ctx context.Context, srv *http.Server, ln net.Listener, grace time.Duration) error {
	sender := make(chan struct{})
	go func() {
		a.runSender(ctx)
		close(sender)
	}()
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	err := srv.Shutdown(sctx)
	<-served
	<-sender
	// An announcement started by a request or the timer finishes first.
	a.sendMu.Lock()
	a.sendMu.Unlock()
	return err
}

// runHashpw reads a password from stdin and prints the ADMIN_PASSWORD_HASH line.
// On a terminal the input is hidden with stty (busybox has it in the image).
func runHashpw() {
	fmt.Fprint(os.Stderr, "Admin password: ")
	hidden := stty("-echo") == nil
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if hidden {
		stty("echo")
		fmt.Fprintln(os.Stderr)
	}
	if err != nil && line == "" {
		fmt.Fprintln(os.Stderr, "no password read")
		os.Exit(1)
	}
	pw := strings.TrimRight(line, "\r\n")
	if len(pw) < 8 {
		fmt.Fprintln(os.Stderr, "password must be at least 8 characters")
		os.Exit(1)
	}
	h, err := hashPassword(pw)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("ADMIN_PASSWORD_HASH=" + h)
}

// stty runs stty on the controlling terminal; it fails when stdin is not one.
func stty(arg string) error {
	cmd := exec.Command("stty", arg)
	cmd.Stdin = os.Stdin
	return cmd.Run()
}
