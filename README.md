# Valeur du stash PoE 2

Lit les onglets spéciaux de ton stash Path of Exile 2 à l'écran et affiche leur prix en divine, onglet par onglet, avec le total. Affiche aussi en jeu le prix des uniques de ton sac.

## Télécharger

[**PoE2-Stash-Valeur.zip**](https://github.com/HuHoudas/poe2-stash/raw/main/telecharger/PoE2-Stash-Valeur.zip) (Windows 64 bits). Dézippe puis double-clique, rien à installer.

L'exe n'est pas signé : si Windows affiche « Windows a protégé votre ordinateur », clique sur « Informations complémentaires », puis « Exécuter quand même ».

## Utiliser

1. Lance le programme : une page s'ouvre dans ton navigateur.
2. En jeu (client anglais, « fenêtré plein écran »), ouvre chaque onglet spécial une seconde ou deux.
3. La page se met à jour toute seule. Pour un onglet normal, passe la souris sur l'objet et fais Ctrl + C.

Onglets lus : Currency, Expedition, Essence, Breach (Catalysts), Abyss, Fragments, Delirium, Ritual, runes kalguuranes, Soul Cores, Idols. Réglé pour un écran 1080p.

## Prix des uniques en jeu

Ouvre ton inventaire : le prix en divine s'affiche sur chaque unique du sac, et la liste avec le total à sa gauche. L'équipement porté est ignoré. Les versions Runeforged et Runemastered affichent le prix de la version normale, et les rolls ne sont pas pris en compte.

PoE 2 doit être en « fenêtré plein écran ». Au premier lancement, compte quelques minutes pour préparer les icônes. L'option se coupe dans la page.

## Ce que fait le programme

- Il capture l'écran seulement quand PoE 2 est au premier plan. Il ne clique pas et n'envoie rien au jeu.
- Les quantités et les images de ton stash restent sur ton PC, dans `%APPDATA%\PoE2StashValeur`.
- Il contacte poe.ninja pour les prix, GitHub pour les mises à jour, et le site du jeu (web.poecdn.com) pour prendre une fois les icônes des uniques, gardées sur ton PC.

## Mises à jour

Il vérifie ce dépôt au lancement puis toutes les 15 minutes. S'il y a une nouvelle version, il la télécharge, la contrôle, se remplace et recharge la page, sans rien demander. Tes données sont gardées.

## Pour modifier

- `app/` : le programme (Go, sans dépendance) et la page `ui.html`.
- `python3 outils/publier.py` : compile, crée le zip et `telecharger/version.json`. Il reste à faire commit et push sur `main`.

Voir [LICENCES.md](LICENCES.md).
