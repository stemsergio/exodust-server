// Command server runs one realm of Exodust: its open-world instance, ticking
// sim, and the WebSocket endpoint the browsers play through.
//
// How the pieces fit:
//
//	main         reads the settings, loads the realm's map, starts everything
//	accounts     player numbers and "one tab per player", for the whole server
//	realm        the open-world instance, and swapping it when the map changes
//	instance     one copy of a map being played: its own loop, state and tabs
//	mapsource    asks exodustWeb for the realm's map, and keeps asking
//	ws, auth     one goroutine per tab: token, then keys in and snapshots out
//	protocol     the messages and closing codes
package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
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
	played := source.load()
	home := newRealm(realmID, played)
	if source.configured() {
		go source.watch(home, played)
	}

	s := &server{
		secret:   secret,
		origins:  strings.Split(os.Getenv("ALLOWED_ORIGINS"), ","),
		accounts: newAccounts(),
		realm:    home,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	log.Printf("realm %d listening on :%s", realmID, port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
