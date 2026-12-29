// Command server runs one realm of Exodust: its open-world instance, ticking
// sim, and the WebSocket endpoint the browsers play through.
//
// How the pieces fit:
//
//	main         reads the settings, loads the realm's map, starts everything,
//	             and on Ctrl+C saves everyone before it stops
//	accounts     player numbers and "one tab per player", for the whole server
//	realm        the open world and the copies of maps players travel to, and
//	             where each connecting player goes
//	instance     one copy of a map being played: its own loop, state and tabs
//	mapsource    asks exodustWeb for maps, and keeps asking
//	characters   the character a player plays: its sheet, its saved state
//	saver        saving: the journal on disk, and the results sent to exodustWeb
//	ws, auth     one goroutine per tab: token, then keys in and snapshots out
//	protocol     the messages and closing codes
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/coder/websocket"
)

func main() {
	secret, err := loadSecret()
	if err != nil {
		log.Fatal(err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	realmID := 1 // the realm exodustWeb creates first
	if v := os.Getenv("REALM_ID"); v != "" {
		realmID, err = strconv.Atoi(v)
		if err != nil || realmID < 1 {
			log.Fatalf("REALM_ID must be a positive number, got %q", v)
		}
	}

	// The realm's map, before anyone can connect: every player is welcomed with
	// it. Then keep asking exodustWeb, so a map chosen there replaces it live.
	source := newMapSource(os.Getenv("EXODUST_WEB_URL"), os.Getenv("GAME_SERVER_API_KEY"), realmID)

	// Saving (since 2026-12-28, plan step 22): the journal first, so what an
	// earlier run never got confirmed goes to exodustWeb before anything new.
	accounts := newAccounts()
	sv, err := newSaver(source, realmID, os.Getenv("JOURNAL_DIR"))
	if err != nil {
		log.Fatal(err)
	}
	if sv != nil {
		sv.ended = accounts.closeSession // a newer play session elsewhere: close the old tab here
		sv.start()
	}

	played := source.load()
	home := newRealm(realmID, played, source, sv)
	if source.configured() {
		go source.watch(home, played)
		go home.watchCopies()
	}

	s := &server{
		secret:   secret,
		origins:  strings.Split(os.Getenv("ALLOWED_ORIGINS"), ","),
		accounts: accounts,
		realm:    home,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	httpServer := &http.Server{Addr: ":" + port, Handler: mux}

	// Ctrl+C (or a stop from the system): save everyone, then stop. Each
	// instance saves where its players' characters stand and closes their
	// tabs; the saver writes it all to the journal and gives exodustWeb a few
	// seconds to confirm it.
	stopping, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-stopping.Done()
		log.Print("stopping: saving everyone")
		home.closeAll(websocket.StatusGoingAway, "the server is stopping")
		sv.close(5 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		httpServer.Shutdown(ctx)
	}()

	log.Printf("realm %d listening on :%s", realmID, port)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-stopping.Done() // ListenAndServe returned because of the stop: let it finish
	log.Print("stopped")
}
