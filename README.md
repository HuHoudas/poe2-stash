# Valeur du stash PoE 2

Lit les onglets spéciaux de ton stash Path of Exile 2 à l'écran et affiche leur prix en divine, onglet par onglet, avec le total. Affiche aussi en jeu le prix des uniques de ton sac, et celui des items de la fenêtre Favours (Ritual).

## Télécharger

[**PoE2-Stash-Valeur.zip**](https://github.com/HuHoudas/poe2-stash/raw/main/telecharger/PoE2-Stash-Valeur.zip) (Windows 64 bits). Dézippe puis double-clique, rien à installer.

L'exe n'est pas signé : si Windows affiche « Windows a protégé votre ordinateur », clique sur « Informations complémentaires », puis « Exécuter quand même ».

## Utiliser

1. Lance le programme : une page s'ouvre dans ton navigateur.
2. En jeu (client anglais, « fenêtré plein écran »), ouvre chaque onglet spécial une seconde ou deux.
3. La page se met à jour toute seule. Pour un onglet normal, passe la souris sur l'objet et fais Ctrl + C. Ces objets sont retirés dès qu'un onglet du stash est relu, pour ne pas compter deux fois.

Onglets lus : Currency, Expedition, Essence, Breach (Catalysts), Abyss, Fragments, Delirium, Ritual, runes kalguuranes, Soul Cores, Idols. Réglé pour un écran 1080p.

Le bouton « Prix des Lineage » en haut de la page liste toutes les Lineage Support Gems avec leur prix. Passe la souris sur une gem pour voir son effet.

## Prix en jeu

Ouvre ton inventaire : le prix en divine s'affiche sur chaque unique du sac, et la liste avec le total à sa gauche. L'équipement porté est ignoré. Les versions Runeforged et Runemastered affichent le prix de la version normale, et les rolls ne sont pas pris en compte.

Fenêtre Favours (Ritual) : même affichage sur les uniques, les omens et la currency, avec la liste à droite de la fenêtre. Les rares n'ont pas de prix. Un « ? » veut dire que deux items se ressemblent trop pour être sûr.

PoE 2 doit être en « fenêtré plein écran ». Au premier lancement, compte quelques minutes pour préparer les icônes. L'option se coupe dans la page.

## Loot filter au prix du jour

Le programme écrit `Stash-Valeur.filter` dans `Documents\My Games\Path of Exile 2`, avec les prix de poe.ninja. En jeu : Options > Game > Item Filter, choisis « Stash-Valeur », puis clique sur le bouton recharger à côté de la liste à chaque mise à jour. Tes autres filtres ne sont pas modifiés.

- Montré : currency et runes Greater et Perfect, tout ce qui vaut au moins 0,05 div, jewels uniques, uniques les plus rares, bases blanches exceptionnelles, items magic tier 4 et 5, rares tier 5 en petit.
- Caché en maps : tout l'or, toutes les essences, les Expedition Tablet, les uncut gems sous le niveau 20, toutes les uncut support gems, le reste de l'équipement, les autres uniques et la petite currency.
- Belts uniques : Heavy Belt et Utility Belt seulement. Les blanches sont montrées aussi, pour les Orb of Chance. Waystones : tier 15 et plus.
- Pour le reste (gems, omens...) : règles STRICT du filtre de NeverSink.

Les réglages sont en haut de `app/filter.go`.

## Ce que fait le programme

- Il capture l'écran seulement quand PoE 2 est au premier plan. Il ne clique pas et n'envoie rien au jeu.
- Les quantités et les images de ton stash restent sur ton PC, dans `%APPDATA%\PoE2StashValeur`.
- Il contacte poe.ninja pour les prix, GitHub pour les mises à jour, et le site du jeu (web.poecdn.com) pour prendre une fois les icônes des uniques. Celles de la currency viennent de poe.ninja. Elles sont gardées sur ton PC.

## Mises à jour

Il vérifie ce dépôt au lancement puis toutes les 15 minutes. S'il y a une nouvelle version, il la télécharge, la contrôle, se remplace et recharge la page, sans rien demander. Tes données sont gardées.

## Pour modifier

- `app/` : le programme (Go, sans dépendance) et la page `ui.html`.
- `python3 outils/publier.py` : compile, crée le zip et `telecharger/version.json`. Il reste à faire commit et push sur `main`.

Voir [LICENCES.md](LICENCES.md).
