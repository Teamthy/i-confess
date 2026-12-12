package auth

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Password strength, decided on the server.
//
// The meter on the sign-up, reset and change-password screens used to be a
// client-side guess that the server never consulted: the browser could call a
// password "Strong" that the API then refused, or "Weak" for one it accepted.
// Now the API scores the password and the clients only draw what it says. The
// same function is what register, reset and change call before they accept a
// password, so the meter and the decision cannot disagree.
//
// The estimate is deliberately simple and explainable, in the spirit of
// zxcvbn but without its dictionaries: it counts the guessing space of the
// characters used, discounts runs that add almost nothing (aaaa, abcd, 4321,
// qwer), and collapses the score for anything on the common-password list or
// built from the person's own name or email. It still follows NIST SP
// 800-63B: no "must contain a symbol" rules (see password_policy.go). A long
// passphrase of plain lowercase words scores well because it is long.

// Strength is the server's verdict on a candidate password.
type Strength struct {
	// Score runs 0 (very weak) to 4 (strong).
	Score int `json:"score"`
	// Label is the word the meter shows for Score.
	Label string `json:"label"`
	// Acceptable is true when the password may be set.
	Acceptable bool `json:"acceptable"`
	// Reasons are why it may not be set. Empty when Acceptable.
	Reasons []string `json:"reasons"`
	// Suggestions are optional ways to make an acceptable password stronger.
	Suggestions []string `json:"suggestions"`
}

// MinAcceptableScore is the lowest score a password may be set with. Two is
// "Fair": eight random lowercase letters, or a two-word passphrase.
const MinAcceptableScore = 2

// StrengthLabels names each score. Clients show these words, not their own.
var StrengthLabels = [5]string{"Very weak", "Weak", "Fair", "Good", "Strong"}

// PasswordHints are personal values a password must not be built from.
type PasswordHints struct {
	Email string
	Name  string
}

// Reason texts. They are user-facing and stable, so tests and clients can
// rely on them.
const (
	ReasonTooShort     = "Use at least 8 characters."
	ReasonTooLong      = "Use at most 256 characters."
	ReasonBlank        = "A password cannot be only spaces."
	ReasonCommon       = "This password appears in lists of common or breached passwords. Choose something less common."
	ReasonPersonal     = "Don't build your password from your name or email address."
	ReasonPredictable  = "This password is too easy to guess. Avoid repeats like aaaa and runs like abcd, 1234 or qwerty."
	suggestLonger      = "Add another word or two. Length is what makes a password hard to guess."
	suggestMix         = "Mixing in a capital, a number or a symbol somewhere other than the end helps a little."
	suggestUnpredicted = "Avoid repeats and runs like aaaa, abcd or 1234."
)

// ScorePassword rates a password without consulting the database. Callers that
// can reach the database should use the API's check, which adds the stored
// blocklist (see Handler.checkPassword); blocked tells this function the
// outcome of that lookup.
func ScorePassword(pw string, hints PasswordHints, blocked bool) Strength {
	s := Strength{Reasons: []string{}, Suggestions: []string{}}
	n := utf8.RuneCountInString(pw)

	switch {
	case n < MinPasswordLength:
		s.Reasons = append(s.Reasons, ReasonTooShort)
	case len(pw) > MaxPasswordLength:
		s.Reasons = append(s.Reasons, ReasonTooLong)
	}
	if n > 0 && strings.TrimSpace(pw) == "" {
		s.Reasons = append(s.Reasons, ReasonBlank)
	}

	bits := estimateBits(pw)
	if blocked || IsCommonPassword(pw) {
		s.Reasons = append(s.Reasons, ReasonCommon)
		bits = math.Min(bits, 10)
	}
	// A name or email inside a password is worth almost nothing to an
	// attacker who targets that account, so it is scored as if it were absent.
	// Only when what is left is too weak on its own is the password refused
	// for it: "Okafor2026" is refused, "okafor-family-hymnbook" is not.
	if rest, found := withoutPersonal(pw, hints); found {
		restBits := estimateBits(rest)
		if restBits < 36 {
			s.Reasons = append(s.Reasons, ReasonPersonal)
			bits = math.Min(bits, 20)
		} else {
			bits = math.Min(bits, restBits+10)
		}
	}

	s.Score = scoreFromBits(bits)
	if n == 0 {
		s.Score = 0
	}
	if s.Score < MinAcceptableScore && len(s.Reasons) == 0 {
		s.Reasons = append(s.Reasons, ReasonPredictable)
	}
	s.Acceptable = len(s.Reasons) == 0
	s.Label = StrengthLabels[s.Score]

	if s.Score < 4 && n > 0 {
		if n < 14 {
			s.Suggestions = append(s.Suggestions, suggestLonger)
		}
		if hasRuns(pw) {
			s.Suggestions = append(s.Suggestions, suggestUnpredicted)
		} else if classes(pw) == 1 && n < 14 {
			s.Suggestions = append(s.Suggestions, suggestMix)
		}
	}
	return s
}

func scoreFromBits(bits float64) int {
	switch {
	case bits < 28:
		return 0
	case bits < 36:
		return 1
	case bits < 50:
		return 2
	case bits < 64:
		return 3
	default:
		return 4
	}
}

// estimateBits is length times the bits per character of the alphabet used,
// where characters that continue a repeat, a run or a keyboard row count for
// a quarter of a character.
func estimateBits(pw string) float64 {
	runes := []rune(pw)
	if len(runes) == 0 {
		return 0
	}
	alphabet := 0
	var lower, upper, digit, symbol, other bool
	for _, r := range runes {
		switch {
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= '0' && r <= '9':
			digit = true
		case r < 128 && unicode.IsPrint(r):
			symbol = true
		default:
			other = true
		}
	}
	if lower {
		alphabet += 26
	}
	if upper {
		alphabet += 26
	}
	if digit {
		alphabet += 10
	}
	if symbol {
		alphabet += 33
	}
	if other {
		alphabet += 100
	}

	effective := 1.0
	lowered := []rune(strings.ToLower(pw))
	for i := 1; i < len(lowered); i++ {
		if predictableStep(lowered[i-1], lowered[i]) {
			effective += 0.25
		} else {
			effective++
		}
	}
	return effective * math.Log2(float64(alphabet))
}

// keyboardRows are the rows a "qwerty"-style password walks along.
var keyboardRows = []string{"`1234567890-=", "qwertyuiop[]", "asdfghjkl;'", "zxcvbnm,./"}

func predictableStep(a, b rune) bool {
	if a == b {
		return true
	}
	// abc, 123 and their reverses.
	if (b-a == 1 || a-b == 1) && (unicode.IsLetter(a) && unicode.IsLetter(b) || unicode.IsDigit(a) && unicode.IsDigit(b)) {
		return true
	}
	for _, row := range keyboardRows {
		i, j := strings.IndexRune(row, a), strings.IndexRune(row, b)
		if i >= 0 && j >= 0 && (i-j == 1 || j-i == 1) {
			return true
		}
	}
	return false
}

func hasRuns(pw string) bool {
	lowered := []rune(strings.ToLower(pw))
	streak := 0
	for i := 1; i < len(lowered); i++ {
		if predictableStep(lowered[i-1], lowered[i]) {
			streak++
			if streak >= 2 {
				return true
			}
		} else {
			streak = 0
		}
	}
	return false
}

func classes(pw string) int {
	var l, u, d, s bool
	for _, r := range pw {
		switch {
		case unicode.IsLower(r):
			l = true
		case unicode.IsUpper(r):
			u = true
		case unicode.IsDigit(r):
			d = true
		default:
			s = true
		}
	}
	c := 0
	for _, b := range []bool{l, u, d, s} {
		if b {
			c++
		}
	}
	return c
}

// withoutPersonal removes the email's local part and each word of the
// person's name (four letters or more, so a short name like "Ade" does not
// count against every password containing "ade") from the lowercased
// password, and reports whether anything was removed.
func withoutPersonal(pw string, hints PasswordHints) (string, bool) {
	p := strings.ToLower(pw)
	var parts []string
	if at := strings.IndexByte(hints.Email, '@'); at > 0 {
		local := strings.ToLower(hints.Email[:at])
		parts = append(parts, local)
		parts = append(parts, strings.FieldsFunc(local, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })...)
	}
	parts = append(parts, strings.Fields(strings.ToLower(hints.Name))...)
	found := false
	for _, part := range parts {
		if utf8.RuneCountInString(part) >= 4 && strings.Contains(p, part) {
			p = strings.ReplaceAll(p, part, "")
			found = true
		}
	}
	return p, found
}

// PasswordCandidates are the forms looked up in the common-password lists:
// the password lowercased, and that with trailing digits and symbols removed
// and common letter swaps undone, so "Password123!" and "P@ssw0rd" are caught
// as "password".
func PasswordCandidates(pw string) []string {
	lower := strings.ToLower(strings.TrimSpace(pw))
	if lower == "" {
		return nil
	}
	out := []string{lower}
	add := func(v string) {
		if v == "" {
			return
		}
		for _, have := range out {
			if have == v {
				return
			}
		}
		out = append(out, v)
	}
	base := strings.TrimRightFunc(lower, func(r rune) bool { return !unicode.IsLetter(r) })
	add(base)
	unleet := strings.NewReplacer("@", "a", "4", "a", "3", "e", "1", "i", "!", "i", "0", "o", "$", "s", "5", "s", "7", "t")
	add(unleet.Replace(lower))
	add(strings.TrimRightFunc(unleet.Replace(base), func(r rune) bool { return !unicode.IsLetter(r) }))
	return out
}

// IsCommonPassword checks the embedded list only. The API also checks the
// password_blocklist table, which can be extended without a release.
func IsCommonPassword(pw string) bool {
	for _, c := range PasswordCandidates(pw) {
		if commonPasswords[c] {
			return true
		}
	}
	return false
}
