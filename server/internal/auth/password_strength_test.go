package auth

import "testing"

func TestScorePasswordOrdersPasswordsSensibly(t *testing.T) {
	cases := []struct {
		pw   string
		want int
	}{
		{"", 0},
		{"abcdefgh", 0},
		{"kqzmwfhp", 2},      // eight random lowercase letters: Fair
		{"correct horse", 3}, // two-word passphrase
		{"xB3$kP9!", 3},      // short but varied
		{"correct horse battery staple", 4},
	}
	for _, tc := range cases {
		if got := ScorePassword(tc.pw, PasswordHints{}, false).Score; got != tc.want {
			t.Errorf("score(%q) = %d, want %d", tc.pw, got, tc.want)
		}
	}
}

func TestScorePasswordExplainsARefusal(t *testing.T) {
	s := ScorePassword("short", PasswordHints{}, false)
	if s.Acceptable || len(s.Reasons) == 0 || s.Reasons[0] != ReasonTooShort {
		t.Fatalf("short password: %+v", s)
	}
	if s.Label != StrengthLabels[s.Score] {
		t.Fatalf("label %q does not match score %d", s.Label, s.Score)
	}
}

func TestScorePasswordRefusesPersonalValues(t *testing.T) {
	hints := PasswordHints{Email: "adaeze.okafor@example.com", Name: "Adaeze Okafor"}
	for _, pw := range []string{"Okafor2026", "adaeze123!", "adaeze.okafor!!"} {
		s := ScorePassword(pw, hints, false)
		if s.Acceptable {
			t.Errorf("accepted %q built from the account's own name or email", pw)
		}
	}
	// A name inside an otherwise strong password does not sink it.
	if s := ScorePassword("okafor family hymnbook", hints, false); !s.Acceptable {
		t.Errorf("rejected a strong passphrase that merely contains the surname: %+v", s)
	}
	// A short name does not ban every password containing its letters.
	if s := ScorePassword("made-up-words-here", PasswordHints{Name: "Ade"}, false); !s.Acceptable {
		t.Errorf("rejected an unrelated password because the name is a substring: %+v", s)
	}
}

func TestScorePasswordHonoursTheDatabaseList(t *testing.T) {
	pw := "unusual-but-listed-phrase"
	if !ScorePassword(pw, PasswordHints{}, false).Acceptable {
		t.Fatal("precondition: the phrase is acceptable on its own")
	}
	s := ScorePassword(pw, PasswordHints{}, true)
	if s.Acceptable || s.Reasons[0] != ReasonCommon {
		t.Fatalf("a password the database lists must be refused as common: %+v", s)
	}
}

func TestPasswordCandidatesUndoTheUsualDisguises(t *testing.T) {
	got := PasswordCandidates("P@ssw0rd123!")
	found := false
	for _, c := range got {
		if c == "password" {
			found = true
		}
	}
	if !found {
		t.Fatalf("candidates %v do not include %q", got, "password")
	}
}
