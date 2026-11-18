// Plateforme des escape games : un serveur local qui affiche le catalogue,
// crée les salles et relaie les messages entre la télé et les téléphones.
//
// La télé (l'« hôte ») fait tourner le jeu. Les téléphones (les « manettes »)
// envoient leurs gestes à la télé, qui leur renvoie ce qu'ils doivent afficher.
// Le serveur ne connaît aucune règle de jeu : il ne fait que relayer.
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

//go:embed web
var webFS embed.FS

var (
	racine  string // dossier qui contient les jeux
	adresse string // adresse vue par les téléphones, ex. http://192.168.1.21:8080
)

func main() {
	port := flag.Int("port", 8080, "port d’écoute")
	dir := flag.String("jeux", "", "dossier des escape games (par défaut : le dossier parent de plateforme)")
	ip := flag.String("ip", "", "adresse IP du PC sur le réseau local (détectée automatiquement)")
	flag.Parse()

	racine = *dir
	if racine == "" {
		racine = trouverRacine()
	}
	racine, _ = filepath.Abs(racine)
	if *ip == "" {
		*ip = ipLocale()
	}
	adresse = fmt.Sprintf("http://%s:%d", *ip, *port)

	// les pages de la plateforme sont lues sur le disque si le dossier existe (modifiables sans recompiler),
	// sinon on utilise la copie intégrée à l'exécutable
	var web fs.FS
	if st, err := os.Stat(filepath.Join(racine, "plateforme", "web")); err == nil && st.IsDir() {
		web = os.DirFS(filepath.Join(racine, "plateforme", "web"))
	} else {
		web, _ = fs.Sub(webFS, "web")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", page(web, "accueil.html"))
	mux.HandleFunc("GET /m", page(web, "manette.html"))
	mux.Handle("GET /plateforme/", sansCache(http.StripPrefix("/plateforme/", http.FileServerFS(web))))
	mux.HandleFunc("GET /api/jeux", apiJeux)
	mux.HandleFunc("POST /api/salles", apiCreerSalle)
	mux.HandleFunc("GET /api/salles/{code}", apiSalle)
	mux.HandleFunc("GET /api/qr", apiQR)
	mux.HandleFunc("GET /jeux/{dossier}/{fichier...}", fichierJeu)
	mux.HandleFunc("GET /ws", connexion)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })

	go menage()

	jeux := catalogue()
	fmt.Printf("\nEscape games : %d jeux trouvés dans %s\n\n", len(jeux), racine)
	fmt.Printf("  Sur la télé (ce PC)   http://localhost:%d\n", *port)
	fmt.Printf("  Pour les téléphones   %s  (même Wi-Fi)\n\n", adresse)
	fmt.Println("Ctrl+C pour arrêter.")
	log.Fatal(http.ListenAndServe(fmt.Sprintf(":%d", *port), mux))
}

// trouverRacine accepte d'être lancé depuis plateforme/ ou depuis le dossier des jeux.
func trouverRacine() string {
	if _, err := os.Stat("plateforme/go.mod"); err == nil {
		return "."
	}
	return ".."
}

// ipLocale renvoie l'adresse du PC sur le réseau local (celle de la route par défaut,
// ce qui écarte les interfaces Docker). Aucun paquet n'est envoyé.
func ipLocale() string {
	if c, err := net.Dial("udp", "192.0.2.1:80"); err == nil {
		defer c.Close()
		return c.LocalAddr().(*net.UDPAddr).IP.String()
	}
	return "localhost"
}

func page(web fs.FS, nom string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFileFS(w, r, web, nom)
	}
}

func sansCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

func ecrireJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// fichierJeu sert les fichiers d'un dossier de jeu, et seulement d'un dossier de jeu
// (pas de .git, pas de fichiers cachés).
func fichierJeu(w http.ResponseWriter, r *http.Request) {
	dossier, fichier := r.PathValue("dossier"), r.PathValue("fichier")
	if jeuParDossier(dossier) == nil {
		http.NotFound(w, r)
		return
	}
	for _, part := range strings.Split(fichier, "/") {
		if part == "" || strings.HasPrefix(part, ".") {
			http.NotFound(w, r)
			return
		}
	}
	// ServeContent plutôt que ServeFile : ServeFile redirige …/index.html vers le dossier,
	// ce qui casse les jeux dont le fichier s'appelle index.html
	f, err := os.Open(filepath.Join(racine, dossier, filepath.FromSlash(fichier)))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}
