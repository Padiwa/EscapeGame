package main

import (
	"crypto/rand"
	"encoding/json"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

// Une salle = une partie en cours : une télé et ses joueurs.
type Salle struct {
	Code    string
	Jeu     Jeu
	mu      sync.Mutex
	tele    *Conn
	joueurs []*Joueur // dans l'ordre d'arrivée, qui sert à répartir les rôles
	maj     time.Time
}

type Joueur struct {
	ID      string `json:"id"`
	Nom     string `json:"nom"`
	Couleur string `json:"couleur"`
	EnLigne bool   `json:"enLigne"`
	conn    *Conn
}

const maxJoueurs = 8

var (
	salles   = map[string]*Salle{}
	sallesMu sync.Mutex
	couleurs = []string{"#ff6b6b", "#4dabf7", "#ffd43b", "#b197fc", "#ff922b", "#f783ac", "#63e6be", "#e9ecef"}
	lettres  = "ABCDEFGHJKLMNPQRSTUVWXYZ" // sans I ni O, trop proches de 1 et 0
	reID     = regexp.MustCompile(`^[a-z0-9]{6,32}$`)
	upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
)

func nouveauCode() string {
	for {
		b := make([]byte, 4)
		for i := range b {
			n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(lettres))))
			b[i] = lettres[n.Int64()]
		}
		c := string(b)
		if salles[c] == nil {
			return c
		}
	}
}

func trouverSalle(code string) *Salle {
	sallesMu.Lock()
	defer sallesMu.Unlock()
	return salles[strings.ToUpper(code)]
}

func lienManette(code string) string { return adresse + "/m?salle=" + url.QueryEscape(code) }

func apiCreerSalle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Jeu string `json:"jeu"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	j := jeuParDossier(req.Jeu)
	if j == nil || !j.Multi {
		ecrireJSON(w, 404, map[string]string{"erreur": "jeu inconnu ou non jouable sur télé"})
		return
	}
	sallesMu.Lock()
	s := &Salle{Code: nouveauCode(), Jeu: *j, maj: time.Now()}
	salles[s.Code] = s
	sallesMu.Unlock()
	log.Printf("salle %s créée : %s", s.Code, j.Titre)
	ecrireJSON(w, 200, map[string]string{"code": s.Code, "lien": lienManette(s.Code), "lancer": j.Lien + "?salle=" + s.Code})
}

// recreerSalle permet à une télé de retrouver sa salle après un redémarrage du serveur
// (les salles ne vivent qu'en mémoire) : elle revient avec le même code, les téléphones aussi.
var reCode = regexp.MustCompile(`^[A-Z]{4}$`)

func recreerSalle(code, dossier string) *Salle {
	code = strings.ToUpper(code)
	j := jeuParDossier(dossier)
	if !reCode.MatchString(code) || j == nil || !j.Multi {
		return nil
	}
	sallesMu.Lock()
	defer sallesMu.Unlock()
	if s := salles[code]; s != nil {
		return s
	}
	s := &Salle{Code: code, Jeu: *j, maj: time.Now()}
	salles[code] = s
	log.Printf("salle %s recréée par la télé : %s", code, j.Titre)
	return s
}

func apiSalle(w http.ResponseWriter, r *http.Request) {
	s := trouverSalle(r.PathValue("code"))
	if s == nil {
		ecrireJSON(w, 404, map[string]string{"erreur": "salle introuvable"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ecrireJSON(w, 200, map[string]any{"code": s.Code, "titre": s.Jeu.Titre, "dossier": s.Jeu.Dossier,
		"lien": lienManette(s.Code), "tele": s.tele != nil})
}

// --- connexions WebSocket ---

type Conn struct {
	ws   *websocket.Conn
	out  chan []byte
	once sync.Once
}

func nouvelleConn(ws *websocket.Conn) *Conn {
	c := &Conn{ws: ws, out: make(chan []byte, 128)}
	go c.ecrire()
	return c
}

func (c *Conn) ecrire() {
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case m, ok := <-c.out:
			if !ok {
				c.ws.WriteMessage(websocket.CloseMessage, nil)
				c.ws.Close()
				return
			}
			c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if c.ws.WriteMessage(websocket.TextMessage, m) != nil {
				c.ws.Close()
				return
			}
		case <-ping.C:
			c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if c.ws.WriteMessage(websocket.PingMessage, nil) != nil {
				c.ws.Close()
				return
			}
		}
	}
}

// envoyer ne bloque jamais : un appareil trop lent est déconnecté, il se reconnectera.
func (c *Conn) envoyer(v any) {
	b, _ := json.Marshal(v)
	defer func() { recover() }() // canal déjà fermé
	select {
	case c.out <- b:
	default:
		c.fermer()
	}
}

func (c *Conn) fermer() { c.once.Do(func() { close(c.out) }) }

func (c *Conn) lire(f func([]byte)) {
	c.ws.SetReadLimit(64 << 10)
	c.ws.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.ws.SetPongHandler(func(string) error { c.ws.SetReadDeadline(time.Now().Add(60 * time.Second)); return nil })
	for {
		_, m, err := c.ws.ReadMessage()
		if err != nil {
			return
		}
		c.ws.SetReadDeadline(time.Now().Add(60 * time.Second))
		f(m)
	}
}

// connexion : /ws?salle=CODE&role=tele  ou  /ws?salle=CODE&role=joueur&id=...&nom=...
func connexion(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	role, id := q.Get("role"), q.Get("id")
	s := trouverSalle(q.Get("salle"))
	if s == nil && role == "tele" {
		s = recreerSalle(q.Get("salle"), q.Get("jeu"))
	}
	if s == nil {
		http.Error(w, "salle introuvable", 404)
		return
	}
	if role != "tele" && (role != "joueur" || !reID.MatchString(id)) {
		http.Error(w, "paramètres invalides", 400)
		return
	}
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := nouvelleConn(ws)
	if role == "tele" {
		s.brancherTele(c)
	} else {
		s.brancherJoueur(c, id, q.Get("nom"))
	}
}

func (s *Salle) listeJoueurs() []Joueur {
	l := make([]Joueur, len(s.joueurs))
	for i, j := range s.joueurs {
		l[i] = *j
		l[i].conn = nil
	}
	return l
}

// annoncer prévient la télé de la liste des joueurs (appelé verrou tenu).
func (s *Salle) annoncer() {
	if s.tele != nil {
		s.tele.envoyer(map[string]any{"t": "joueurs", "liste": s.listeJoueurs()})
	}
}

func (s *Salle) brancherTele(c *Conn) {
	s.mu.Lock()
	if s.tele != nil {
		s.tele.fermer() // une nouvelle télé (rechargement de la page) remplace l'ancienne
	}
	s.tele = c
	s.maj = time.Now()
	s.annoncer()
	for _, j := range s.joueurs {
		if j.conn != nil {
			j.conn.envoyer(map[string]any{"t": "tele", "ok": true})
		}
	}
	s.mu.Unlock()
	log.Printf("salle %s : télé connectée", s.Code)

	c.lire(func(m []byte) {
		var msg struct {
			T string          `json:"t"`
			A string          `json:"a"`
			D json.RawMessage `json:"d"`
		}
		if json.Unmarshal(m, &msg) != nil || msg.T != "envoi" {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, j := range s.joueurs {
			if j.conn != nil && (msg.A == "*" || msg.A == j.ID) {
				j.conn.envoyer(map[string]any{"t": "msg", "d": msg.D})
			}
		}
	})

	s.mu.Lock()
	if s.tele == c {
		s.tele = nil
		for _, j := range s.joueurs {
			if j.conn != nil {
				j.conn.envoyer(map[string]any{"t": "tele", "ok": false})
			}
		}
	}
	s.maj = time.Now()
	s.mu.Unlock()
	c.fermer()
	log.Printf("salle %s : télé déconnectée", s.Code)
}

func nettoyerNom(n string, rang int) string {
	n = strings.Join(strings.Fields(n), " ")
	if utf8.RuneCountInString(n) > 18 {
		n = string([]rune(n)[:18])
	}
	if n == "" {
		n = "Joueur " + string(rune('1'+rang))
	}
	return n
}

func (s *Salle) brancherJoueur(c *Conn, id, nom string) {
	s.mu.Lock()
	var j *Joueur
	for _, x := range s.joueurs {
		if x.ID == id {
			j = x
		}
	}
	if j == nil {
		if len(s.joueurs) >= maxJoueurs {
			s.mu.Unlock()
			c.envoyer(map[string]any{"t": "plein"})
			c.fermer()
			return
		}
		j = &Joueur{ID: id, Couleur: couleurs[len(s.joueurs)%len(couleurs)]}
		s.joueurs = append(s.joueurs, j)
		log.Printf("salle %s : %s rejoint la partie", s.Code, nettoyerNom(nom, len(s.joueurs)-1))
	}
	if nom != "" || j.Nom == "" {
		j.Nom = nettoyerNom(nom, len(s.joueurs)-1)
	}
	if j.conn != nil {
		j.conn.fermer() // même téléphone reconnecté : on garde la nouvelle connexion
	}
	j.conn, j.EnLigne = c, true
	s.maj = time.Now()
	c.envoyer(map[string]any{"t": "bienvenue", "id": j.ID, "nom": j.Nom, "couleur": j.Couleur,
		"titre": s.Jeu.Titre, "tele": s.tele != nil})
	s.annoncer()
	s.mu.Unlock()

	c.lire(func(m []byte) {
		if string(m) == "ping" { // battement du téléphone : il vérifie que la connexion est vivante
			c.envoyer(map[string]string{"t": "pong"})
			return
		}
		if !json.Valid(m) {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.tele != nil {
			s.tele.envoyer(map[string]any{"t": "msg", "de": j.ID, "d": json.RawMessage(m)})
		}
	})

	s.mu.Lock()
	if j.conn == c {
		j.conn, j.EnLigne = nil, false
		s.annoncer()
	}
	s.maj = time.Now()
	s.mu.Unlock()
	c.fermer()
}

// menage supprime les salles abandonnées depuis plus de 3 heures.
func menage() {
	for range time.Tick(10 * time.Minute) {
		sallesMu.Lock()
		for code, s := range salles {
			s.mu.Lock()
			vide := s.tele == nil
			for _, j := range s.joueurs {
				vide = vide && j.conn == nil
			}
			if vide && time.Since(s.maj) > 3*time.Hour {
				delete(salles, code)
			}
			s.mu.Unlock()
		}
		sallesMu.Unlock()
	}
}
