package main

import (
	"regexp"
	"strconv"
	"strings"
)

// Item lu dans le texte que le jeu copie avec Ctrl+C.
type Copied struct {
	Name  string
	Qty   int64
	Stack bool // une ligne "Taille de pile: x/y" est présente
	Nums  []string
}

const numCls = `[0-9][0-9.,' \x{00a0}\x{202f}\x{2009}\x{2019}]*`

// Indépendant de la langue : "Stack Size: 1,234/20", "Taille de la pile : 1 234/20"...
var stackRe = regexp.MustCompile(`^[^:：]+[:：][\s\x{00a0}\x{202f}]*(` + numCls + `)/[\s\x{00a0}\x{202f}]*` + numCls + `$`)
var levelRe = regexp.MustCompile(`^[^:：]+[:：][\s\x{00a0}\x{202f}]*([0-9]{1,2})(?:\s*\(.*\))?$`)

func digits(s string) int64 {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	n, err := strconv.ParseInt(b.String(), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func parseItem(text string) (Copied, bool) {
	var c Copied
	if len(text) > 20000 {
		return c, false
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	var head []string
	i := 0
	for ; i < len(lines); i++ {
		l := strings.TrimSpace(lines[i])
		if strings.HasPrefix(l, "-----") {
			break
		}
		if l != "" {
			head = append(head, l)
		}
	}
	// Classe, rareté, nom, puis un séparateur : sinon ce n'est pas un objet du jeu.
	if i >= len(lines) || len(head) < 3 || len(head) > 5 ||
		!strings.ContainsAny(head[0], ":：") || !strings.ContainsAny(head[1], ":：") {
		return c, false
	}
	c.Name = head[len(head)-1]
	c.Qty = 1
	for _, l := range lines[i:] {
		l = strings.TrimSpace(l)
		if !c.Stack {
			if m := stackRe.FindStringSubmatch(l); m != nil {
				c.Qty, c.Stack = digits(m[1]), true
				continue
			}
		}
		if m := levelRe.FindStringSubmatch(l); m != nil {
			c.Nums = append(c.Nums, m[1])
		}
	}
	return c, true
}

func norm(s string) string {
	s = strings.NewReplacer("’", "'", "\u00a0", " ", "\u202f", " ").Replace(s)
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}
