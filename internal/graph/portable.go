package graph

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/andycondon/loremason/internal/id"
)

// linkTarget finds the target of an inline markdown link, [text](target), or
// of a reference definition, [name]: target. A target is either inside angle
// brackets, where it may hold spaces, or ends at the first space or closing
// parenthesis.
var linkTarget = regexp.MustCompile(`\[[^\]]*\]\(\s*(?:<([^>\n]*)>|([^)\s]+))|(?m:^ {0,3}\[[^\]]+\]:[ \t]*(?:<([^>\n]*)>|(\S+)))`)

// portable reports whether a link target works wherever the body is copied
// to: an anchor, an address with a scheme, or one that starts with //.
func portable(target string) bool {
	if strings.HasPrefix(target, "#") || strings.HasPrefix(target, "//") {
		return true
	}
	u, err := url.Parse(target)
	return err == nil && u.Scheme != ""
}

// UnportableLinks returns what in the body would not work once the body is
// copied out of the repo, such as into a GitHub issue: the IDs of records in
// g, and markdown links, inline or by reference, with no scheme that aren't anchors.
// A record ID inside a link that works anywhere, such as in a web address, isn't reported. Each is described
// once, record IDs first in the order found, then links. A sub-record and an
// unreadable file have none.
func (n *Node) UnportableLinks(g *Graph) []string {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil {
		return nil
	}
	body := n.File.Record.Body
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	// Scan for IDs in what is left once the links that work anywhere are
	// blanked out, and report the others as links.
	scan := []byte(body)
	var links []string
	for _, m := range linkTarget.FindAllStringSubmatchIndex(body, -1) {
		for i := 2; i < len(m); i += 2 {
			if m[i] < 0 {
				continue
			}
			target := body[m[i]:m[i+1]]
			if portable(target) {
				for j := m[i]; j < m[i+1]; j++ {
					scan[j] = ' '
				}
			} else if target != "" {
				links = append(links, target)
			}
			break
		}
	}
	tokens := strings.FieldsFunc(string(scan), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_')
	})
	for _, tok := range tokens {
		if _, ok := id.Prefix(tok); ok && g.Node(tok) != nil {
			add("record ID " + tok)
		}
	}
	for _, target := range links {
		add(fmt.Sprintf("relative link %s", target))
	}
	return out
}
