# Plateforme des escape games

Un petit serveur qui tourne sur le PC. Il affiche le catalogue des escape games sur la télé, lance une partie, et laisse chaque joueur la rejoindre avec son téléphone.

- **La télé** (le PC branché dessus) affiche le jeu : les décors, le chrono, les documents, le son.
- **Les téléphones** servent de manettes. Chaque joueur scanne le QR code affiché sur la télé, entre son prénom, et peut ensuite :
  - toucher les boutons de l'écran affiché sur la télé (compartiments, objets déjà examinés, équipage, réponses…) ;
  - déplacer **son propre curseur** sur la télé avec le pavé tactile, pour fouiller les décors ;
  - taper les codes des cadenas avec le clavier du téléphone ;
  - lire les documents découverts sur son propre écran ;
  - tenir son poste pendant les épreuves à plusieurs (la remontée du *Silence de l'Orque*, la galerie de *Rien ne va plus*).

Pour l'instant, **Le Silence de l'Orque** et **Rien ne va plus** se jouent de cette façon. Les autres jeux s'ouvrent depuis l'accueil, sur un seul écran, comme avant.

## Lancer

Il faut Go (1.22 ou plus récent).

```sh
cd plateforme
go run .
```

Le serveur affiche deux adresses :

```
  Sur la télé (ce PC)   http://localhost:8080
  Pour les téléphones   http://192.168.1.21:8080  (même Wi-Fi)
```

1. Sur le PC branché à la télé, ouvrez `http://localhost:8080` (F11 pour le plein écran).
2. Cliquez sur **Lancer sur la télé**.
3. Chaque joueur scanne le QR code. Les téléphones doivent être sur le même Wi-Fi que le PC.
4. Quand tout le monde est là, lancez la partie (**Prendre le quart**, **Entrer dans le casino**…), à la souris ou depuis un téléphone.

Pour en faire un exécutable autonome : `go build -o escape-games .` puis `./escape-games`.

Options :

| Option | Rôle |
| --- | --- |
| `-port 8080` | port d'écoute |
| `-ip 192.168.1.21` | adresse du PC à mettre dans le QR code, si celle détectée n'est pas la bonne |
| `-jeux /chemin` | dossier des escape games (par défaut : le dossier parent de `plateforme`) |

### Si les téléphones n'arrivent pas à se connecter

- Vérifiez qu'ils sont sur le même Wi-Fi que le PC, et pas sur un réseau invité.
- Le pare-feu du PC bloque peut-être le port. Sous Manjaro, avec `ufw` : `sudo ufw allow 8080/tcp` ; avec `firewalld` : `sudo firewall-cmd --add-port=8080/tcp`.
- Si le PC a plusieurs cartes réseau, passez la bonne adresse avec `-ip`.

### Le son

Le navigateur n'autorise le son qu'après un vrai clic sur la page. En lançant la partie depuis l'accueil, ce clic compte déjà. Après un rechargement de la page, un bandeau jaune demande de cliquer une fois sur la télé.

## Ajouter un jeu au catalogue

Chaque dossier de jeu contient un fichier `jeu.json` :

```json
{
  "titre": "Le Silence de l’Orque",
  "fichier": "Le Silence de l’Orque — Escape game à 2.html",
  "resume": "1962. Un sous-marin échoué à 118 mètres…",
  "duree": "45 min",
  "joueurs": "2 à 6",
  "multi": true
}
```

Un nouveau dossier avec ce fichier apparaît dans l'accueil sans redémarrer le serveur. Avec `"multi": false`, le jeu s'ouvre sur un seul écran. Avec `"multi": true`, il propose **Lancer sur la télé**, mais le jeu doit alors être adapté (voir plus bas).

## Comment ça marche

```
plateforme/
  main.go       serveur web : accueil, fichiers des jeux, QR codes
  jeux.go       catalogue (lecture des jeu.json)
  salles.go     salles et relais des messages (WebSocket)
  web/
    accueil.html   catalogue, affiché sur la télé
    manette.html   page des téléphones, la même pour tous les jeux
    tele.js        module chargé par un jeu en mode télé
```

Le serveur ne connaît aucune règle de jeu : il crée une **salle** (un code de 4 lettres), puis relaie les messages entre la télé et les téléphones. C'est la page du jeu, sur la télé, qui fait tourner la partie, vérifie les réponses et décide de ce que chaque téléphone affiche.

Une salle vit tant que la télé ou un joueur y est connecté, et disparaît après 3 heures d'abandon. Un téléphone qui se met en veille ou recharge la page retrouve sa place, sa couleur et son poste. Si la page de la télé est rechargée, la partie reprend où elle en était : elle est sauvegardée dans le navigateur de la télé, salle par salle.

Le fichier HTML d'un jeu reste jouable seul, en double-cliquant dessus : le mode télé ne s'active que lorsqu'il est lancé depuis la plateforme, avec `?salle=CODE` dans l'adresse.

### Adapter un jeu au mode télé

1. Charger `tele.js` seulement en mode télé, juste avant le script du jeu :

   ```html
   <script>if(/[?&]salle=/.test(location.search))document.write('<script src="/plateforme/tele.js"><\/script>')</script>
   ```

2. Dans le jeu, si `window.Tele` existe, brancher la partie. L'essentiel de l'API :

   | Appel | Rôle |
   | --- | --- |
   | `Tele.panneau(el, {role})` | affiche le QR code et la liste des joueurs dans `el` |
   | `Tele.joueurs()` | liste des joueurs `{id, nom, couleur, enLigne}`, dans l'ordre d'arrivée |
   | `Tele.vue((joueur, rang) => vue)` | ce que chaque téléphone affiche, recalculé 5 fois par seconde et envoyé seulement s'il change |
   | `Tele.contexte({titre, lignes, groupes, etiquette})` | construit la liste des boutons à partir des éléments de la page : le téléphone qui touche un bouton déclenche un vrai clic sur la télé |
   | `Tele.surMessage((joueur, msg) => …)` | messages propres au jeu (dans l'Orque : `doc` et `tenir`) |
   | `Tele.envoyer(id, msg)` | envoie un message à un téléphone (`'*'` pour tous) |
   | `Tele.relayer(el, f)` | recopie un message affiché sur la télé (un toast) sur les téléphones |
   | `Tele.surActivation(f)` | appelé au premier vrai clic sur la télé (pour démarrer le son) |

   Le curseur, le pavé, le défilement et le clavier distant n'ont rien à adapter : `tele.js` envoie au jeu les mêmes événements que la souris et le clavier.

3. Passer `"multi": true` dans `jeu.json`.

*Le Silence de l'Orque* et *Rien ne va plus* en donnent deux exemples complets : la fonction `modeTele()`, à la fin de leur script.
