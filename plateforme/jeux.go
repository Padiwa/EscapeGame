package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"

	qrcode "github.com/skip2/go-qrcode"
)

// Jeu décrit un escape game. Chaque dossier de jeu contient un fichier jeu.json ;
// pour ajouter un jeu au catalogue, il suffit d'ajouter son dossier avec ce fichier.
type Jeu struct {
	Dossier string `json:"dossier"`
	Titre   string `json:"titre"`
	Fichier string `json:"fichier"`
	Annee   int    `json:"annee"` // année où se passe l'enquête
	Cadre   string `json:"cadre"` // où elle se passe, en quelques mots
	Resume  string `json:"resume"`
	Duree   string `json:"duree"`
	Joueurs string `json:"joueurs"`
	Multi   bool   `json:"multi"` // jouable avec la télé et les téléphones
	Lien    string `json:"lien"`  // calculé : adresse du fichier du jeu
	// calculé : adresse de couverture.jpg (ou .png, .webp) si le dossier du jeu en contient une
	Couverture string `json:"couverture,omitempty"`
}

// catalogue relit les dossiers à chaque appel : un jeu ajouté apparaît sans redémarrer.
func catalogue() []Jeu {
	entrees, _ := os.ReadDir(racine)
	var jeux []Jeu
	for _, e := range entrees {
		if !e.IsDir() || e.Name()[0] == '.' {
			continue
		}
		b, err := os.ReadFile(filepath.Join(racine, e.Name(), "jeu.json"))
		if err != nil {
			continue
		}
		var j Jeu
		if json.Unmarshal(b, &j) != nil || j.Fichier == "" {
			continue
		}
		j.Dossier = e.Name()
		if j.Titre == "" {
			j.Titre = e.Name()
		}
		j.Lien = "/jeux/" + url.PathEscape(j.Dossier) + "/" + url.PathEscape(j.Fichier)
		for _, ext := range []string{"jpg", "png", "webp"} {
			if _, err := os.Stat(filepath.Join(racine, e.Name(), "couverture."+ext)); err == nil {
				j.Couverture = "/jeux/" + url.PathEscape(j.Dossier) + "/couverture." + ext
				break
			}
		}
		jeux = append(jeux, j)
	}
	sort.SliceStable(jeux, func(a, b int) bool {
		if jeux[a].Annee != jeux[b].Annee {
			return jeux[a].Annee < jeux[b].Annee // par ordre chronologique
		}
		return jeux[a].Titre < jeux[b].Titre
	})
	return jeux
}

func jeuParDossier(d string) *Jeu {
	for _, j := range catalogue() {
		if j.Dossier == d {
			return &j
		}
	}
	return nil
}

func apiJeux(w http.ResponseWriter, r *http.Request) {
	ecrireJSON(w, 200, catalogue())
}

func apiQR(w http.ResponseWriter, r *http.Request) {
	d := r.URL.Query().Get("d")
	if d == "" || len(d) > 500 {
		http.Error(w, "paramètre d manquant", 400)
		return
	}
	png, err := qrcode.Encode(d, qrcode.Medium, 360)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(png)
}
