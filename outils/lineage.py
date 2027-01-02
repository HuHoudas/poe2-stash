#!/usr/bin/env python3
"""Refait app/assets/lineage.json depuis les données du jeu (github.com/repoe-fork/poe2) :
   python3 -I outils/lineage.py skill_gems.json skills.json"""
import json, os, re, sys

R = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
gems, skills = (json.load(open(f)) for f in sys.argv[1:3])
plain = lambda s: re.sub(r'\[([^\]|]*)(?:\|([^\]]*))?\]', lambda m: m[2] or m[1], s).replace('\r', '').replace('thatHit', 'that Hit')

def stats(i, fixed=False):  # fixed : sans les valeurs qui dépendent du niveau
    out, k = [], skills.get(i) or {}
    for st in k.get('stat_sets', []):
        x = st.get('static', {})
        t = {**x.get('stat_text', {}), **({} if fixed else st['per_level'].get('1', {}).get('stat_text') or {})}
        for o in [*x.get('tooltip_order', []), *t]:
            v = plain(t.pop(o, '')).strip()
            # retour de simple mise en page -> espace ; nouvelle phrase -> gardé
            v = re.sub(r'\s*\n\s*(?!(?:Supported|Enemies|Spells|Maximum|All) )', ' ', v)
            if fixed and re.match(r'Deals [\d.]+ ', v):
                continue
            if v and 'DNT' not in v and v not in out:
                out.append(v)
    return out

L = {}
for g in gems.values():
    if not g.get('is_lineage') or g['base_item'].get('release_state') != 'released':
        continue
    n, ids = g['base_item']['display_name'], g['grants_skills']
    e = {'text': re.sub(r'\s+', ' ', plain(g.get('support_text') or '')).strip(), 'stats': stats(ids[0])}
    c = (skills.get(ids[0]) or {}).get('static', {}).get('cost_multiplier', 100)
    if c != 100:
        e['cost'] = c
    for i in ids[1:]:
        k = skills.get(i) or {}
        a = k.get('active_skill') or {}
        e.setdefault('extra', []).append({'name': a.get('display_name') or '', 'text': plain(a.get('description') or '').strip(), 'stats': stats(i, True)})
    w = {k[:3].title(): v for k, v in g['requirement_weights'].items() if v}
    e['attr'] = ' / '.join(w)
    if 'DNT' not in n + e['text']:
        L[n] = e
json.dump(dict(sorted(L.items())), open(R + '/app/assets/lineage.json', 'w'), ensure_ascii=False, indent=0)
print(len(L), 'Lineage')
