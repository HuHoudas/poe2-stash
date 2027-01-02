#!/usr/bin/env python3
"""Ouvre la vraie page dans un navigateur et vérifie qu'elle se remplit : python3 -I outils/verifier_page.py [capture.png]"""
import os, subprocess, sys, tempfile, time
from playwright.sync_api import sync_playwright

A = os.path.dirname(os.path.dirname(os.path.abspath(__file__))) + '/app'
with tempfile.TemporaryDirectory() as d:
    subprocess.run(['go', 'build', '-ldflags', '-X main.stackHost=' + os.environ.get('ICON_HOST', 'https://assets.poe.ninja/'), '-o', d + '/prog', '.'], cwd=A, check=True)
    # Prix injoignables exprès : la page doit s'afficher même sans réseau.
    e = {**os.environ, 'XDG_CONFIG_HOME': os.environ.get('PAGE_CFG', d), 'NINJA_URL': os.environ.get('NINJA_URL', 'http://127.0.0.1:9'), 'DOCS_DIR': d, 'CLIP_FILE': d + '/clip'}
    p = subprocess.Popen([d + '/prog', '--maj'], env=e, cwd=d)
    try:
        time.sleep(float(os.environ.get("ATTENTE", "4")))
        with sync_playwright() as w:
            b = w.chromium.launch(args=['--no-proxy-server'])
            g = b.new_page(viewport={'width': 1620, 'height': 960})
            bad = []
            g.on('pageerror', lambda x: bad.append(str(x)))
            g.goto('http://127.0.0.1:47823/')
            g.wait_for_timeout(2500)
            auto, tabs, name = g.inner_text('#auto'), g.locator('.tab').count(), g.inner_text('#sn')
            if g.locator('.tab', has_text='Ctrl+C').count():
                g.locator('.tab', has_text='Ctrl+C').click()
                g.wait_for_timeout(800)
                print('Ctrl+C :', g.inner_text('#nopic'))
            g.click('#lin')
            g.wait_for_timeout(1200)
            lin = g.inner_text('#lm')
            print('Lineage :', g.locator('#ll li').count(), '|', lin)
            if g.locator('#ll img').count():
                g.evaluate("document.querySelectorAll('#ll img').forEach(i=>i.loading='eager')")
                g.wait_for_timeout(2500)
                print('images :', g.evaluate("[...document.querySelectorAll('#ll img')].filter(i=>i.naturalWidth>1).length"))
            if len(sys.argv) > 2:
                g.screenshot(path=sys.argv[2])
                for n, f in (("Atziri's Communion", 1), ("Dialla's Desire", 2), ("Ailith's Chimes", 3)):
                    g.locator('#ll li', has_text=n).hover()
                    g.wait_for_timeout(500)
                    print('infobulle :', g.inner_text('#tip').replace('\n', ' / '))
                    g.screenshot(path=sys.argv[2].replace('.png', f'{f}.png'))
                g.fill('#lq', 'uhtred')
                print('recherche :', g.locator('#ll li').all_inner_texts())
            g.click('#lx')
            if g.locator('#ld').is_visible():
                bad.append('fenêtre Lineage non fermée')
            if len(sys.argv) > 1:
                g.screenshot(path=sys.argv[1])
            b.close()
        if bad or not auto or tabs < 11 or not name or not lin:
            sys.exit(f'PAGE CASSÉE : {bad} {auto!r} {tabs} {name!r}')
        print('Page OK :', tabs, 'onglets')
    finally:
        p.kill()
