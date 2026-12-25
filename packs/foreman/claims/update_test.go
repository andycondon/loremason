package claims_test

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andycondon/loremason/packs/foreman/claims"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// keptPage and keptRules are a page of three sentences and the file that proves
// them, a line each.
const (
	keptPage  = "# Page\n\nIt opens.\n\nIt shuts.\n\nIt locks.\n"
	keptRules = "opens\nshuts\nlocks\n"
)

func keptClaim(text string, line int) claims.Given {
	return claims.Given{Text: text, Basis: "enforced", Proofs: []claims.Place{lines("rules.txt", line, line)}}
}

func keptRepo(page, rules string) fstest.MapFS {
	return fstest.MapFS{
		"docs/page.md": {Data: []byte(page)},
		"rules.txt":    {Data: []byte(rules)},
	}
}

func proveIn(t *testing.T, repo fstest.MapFS, given ...claims.Given) claims.Saved {
	t.Helper()
	shipped, err := toolset.Shipped()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := claims.Prove(t.Context(), "docs/page.md", given, repo, shipped, nil)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func dueIn(t *testing.T, repo fstest.MapFS, s claims.Saved) ([]claims.Doubtful, error) {
	t.Helper()
	shipped, err := toolset.Shipped()
	if err != nil {
		t.Fatal(err)
	}
	return claims.Due(t.Context(), []claims.Saved{s}, repo, shipped, nil)
}

// savedThree is the claims of keptPage, proved by keptRules.
func savedThree(t *testing.T) claims.Saved {
	t.Helper()
	return proveIn(t, keptRepo(keptPage, keptRules),
		keptClaim("It opens.", 1), keptClaim("It shuts.", 2), keptClaim("It locks.", 3))
}

func update(t *testing.T, s claims.Saved, fresh []claims.Claim, drop ...string) claims.Saved {
	t.Helper()
	got, err := claims.Update(s, fresh, drop)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func noneDue(t *testing.T, repo fstest.MapFS, s claims.Saved) {
	t.Helper()
	doubtful, err := dueIn(t, repo, s)
	if err != nil || len(doubtful) != 0 {
		t.Errorf("due lists %+v, %v; want nothing", doubtful, err)
	}
}

func textsOf(s claims.Saved) []string {
	var out []string
	for _, c := range s.Claims {
		out = append(out, c.Text)
	}
	return out
}

func TestUpdateSavesClaimsThatAreStillTrueAgain(t *testing.T) {
	old := savedThree(t)
	repo := keptRepo(keptPage, "opens wide\nshuts tight\nlocks\n")
	doubtful, err := dueIn(t, repo, old)
	if err != nil || len(doubtful) != 2 {
		t.Fatalf("due lists %+v, %v; want two claims", doubtful, err)
	}
	fresh := proveIn(t, repo, keptClaim("It opens.", 1), keptClaim("It shuts.", 2))

	got := update(t, old, fresh.Claims)

	want := []claims.Claim{fresh.Claims[0], fresh.Claims[1], old.Claims[2]}
	if !reflect.DeepEqual(got.Claims, want) {
		t.Errorf("got %+v, want %+v", got.Claims, want)
	}
	noneDue(t, repo, got)
}

func TestUpdatePutsACorrectedSentenceInPlaceOfTheOldClaim(t *testing.T) {
	old := savedThree(t)
	repo := keptRepo(strings.Replace(keptPage, "It shuts.", "It slams.", 1), "opens\nslams\nlocks\n")
	fresh := proveIn(t, repo, keptClaim("It slams.", 2))

	got := update(t, old, fresh.Claims, "It shuts.")

	if want := []string{"It opens.", "It locks.", "It slams."}; !reflect.DeepEqual(textsOf(got), want) {
		t.Errorf("got %q, want %q", textsOf(got), want)
	}
	noneDue(t, repo, got)
}

func TestUpdateDropsTheClaimOfASentenceTakenOffThePage(t *testing.T) {
	old := savedThree(t)
	repo := keptRepo(strings.Replace(keptPage, "It shuts.\n\n", "", 1), keptRules)

	got := update(t, old, nil, "It shuts.")

	if want := []claims.Claim{old.Claims[0], old.Claims[2]}; !reflect.DeepEqual(got.Claims, want) {
		t.Errorf("got %+v, want %+v", got.Claims, want)
	}
	if !reflect.DeepEqual(old, savedThree(t)) {
		t.Errorf("the claims given were changed: %+v", old)
	}
	noneDue(t, repo, got)
}

func TestUpdateKnowsASentenceByItsWords(t *testing.T) {
	said := func(text, basis string) claims.Claim {
		return claims.Claim{Text: text, Basis: claims.Basis(basis)}
	}
	old := claims.Saved{Page: "docs/page.md", Claims: []claims.Claim{
		said("It is\nshut.", "told"), said("It opens.", "told"), said("It  is shut.", "observed"),
		said("It\tlocks.", "told"), said("It locks.", "observed"),
	}}
	for name, c := range map[string]struct {
		fresh []claims.Claim
		drop  []string
		want  []claims.Claim
	}{
		"a fresh claim replaces every claim with its text, where the first stood": {
			fresh: []claims.Claim{said("It is shut.", "enforced")},
			want:  []claims.Claim{said("It is shut.", "enforced"), old.Claims[1], old.Claims[3], old.Claims[4]},
		},
		"a drop takes every claim with its sentence": {
			drop: []string{" It locks. "},
			want: old.Claims[:3],
		},
		"a claim with a new text goes at the end": {
			fresh: []claims.Claim{said("It hums.", "told")},
			want:  append(append([]claims.Claim{}, old.Claims...), said("It hums.", "told")),
		},
		"a sentence dropped and given goes at the end": {
			fresh: []claims.Claim{said("It opens.", "enforced")},
			drop:  []string{"It opens."},
			want: []claims.Claim{old.Claims[0], old.Claims[2], old.Claims[3], old.Claims[4],
				said("It opens.", "enforced")},
		},
	} {
		got, err := claims.Update(old, c.fresh, c.drop)
		want := claims.Saved{Page: old.Page, Claims: c.want}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, %v; want %+v", name, got, err, want)
		}
	}
}

func TestUpdateRefusesToDropWhatNoClaimHas(t *testing.T) {
	_, err := claims.Update(savedThree(t), nil, []string{"It hums.", "It opens.", "It rings."})
	if err == nil {
		t.Fatal("no error")
	}
	for _, say := range []string{`"It hums."`, `"It rings."`} {
		if !strings.Contains(err.Error(), say) {
			t.Errorf("%q doesn't say %q", err, say)
		}
	}
	if strings.Contains(err.Error(), "It opens.") {
		t.Errorf("%q names a sentence a claim has", err)
	}
}
