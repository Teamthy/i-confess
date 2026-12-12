package auth

import (
	"errors"
	"strings"
)

// Password policy, per NIST SP 800-63B.
//
// The guidance is deliberately counter-intuitive and worth stating, because the
// obvious approach makes security worse:
//
//   - Enforce a minimum length. Length is what actually resists guessing.
//   - Do NOT enforce composition rules. Requiring a symbol does not make a
//     password harder to guess; it makes people append "1!" to the same word
//     they would have used anyway, and every attacker's dictionary knows that.
//   - Do NOT force periodic rotation. It produces the same password with an
//     incremented digit, and teaches people to write them down.
//   - DO check against known-compromised values. This is the control that
//     removes the most real-world risk, because the passwords that get breached
//     are overwhelmingly the ones everyone already guessed.
//
// Before this file the only check in the codebase was "len(password) < 8", in
// two places, which accepted "password" and "12345678".

const (
	// MinPasswordLength is the floor. Eight is NIST's minimum; longer is
	// always accepted and encouraged by the client.
	MinPasswordLength = 8
	// MaxPasswordLength bounds the bcrypt input. bcrypt truncates at 72 bytes
	// silently, so anything above that gives a false sense of length. 256 is
	// generous and stops a caller from sending a megabyte to be hashed.
	MaxPasswordLength = 256
)

// commonPasswords is the embedded floor of the common-password check: values
// that dominate every published breach corpus, plus the words a faith app's
// members reach for first. It works with no database. The fuller list lives
// in the password_blocklist table (migration 0044), which an operator can
// extend without a release. Neither replaces a full breach corpus such as Have
// I Been Pwned's; that choice is G-33. Entries are lowercase, and a password
// is matched with its trailing digits and symbols removed and letter swaps
// undone (see PasswordCandidates), so short words here also catch
// "monkey2026!" and "P@ssw0rd".
var commonPasswords = func() map[string]bool {
	m := make(map[string]bool, len(CommonPasswordList))
	for _, v := range CommonPasswordList {
		m[v] = true
	}
	return m
}()

// CommonPasswordList is exported so the migration test can confirm the
// database list contains every embedded entry.
var CommonPasswordList = strings.Fields(`
password password1 password12 password123 passw0rd p@ssword p@ssw0rd pass pass1234 passpass
123456 1234567 12345678 123456789 1234567890 12345678910 0123456789 987654321 87654321 11111111
00000000 22222222 55555555 66666666 88888888 99999999 12121212 11223344 12341234 123123123
qwerty qwerty1 qwerty12 qwerty123 qwertyui qwertyuiop asdfgh asdfghjk asdfghjkl zxcvbnm
1q2w3e4r 1qaz2wsx qazwsx qwer1234 abc123 abc12345 abcd1234 abcdefg abcdefgh abcdefg1
iloveyou iloveyou1 letmein letmein1 welcome welcome1 admin admin123 administrator root
football baseball basketball soccer trustno1 whatever changeme test1234 hello123 hello
monkey dragon master shadow sunshine princess superman batman michael jordan charlie
freedom computer internet secret secret123 starwars pokemon loveme lovely love
flower summer winter spring autumn mustang killer access default guest login
jesus jesus1 jesuschrist jesusislord jesuslovesme jesussaves lovejesus ilovejesus
christ christian blessed blessing blessings faith faithful grace hope amen hallelujah
alleluia halleluyah praise praisegod praisethelord godisgood godislove godisable
godfirst godbless godblessme godsfavour godsgrace godsplan glory heaven holy holyspirit
emmanuel immanuel jehovah yahweh messiah saviour savior redeemer lord thelord lordjesus
bible church pastor prayer psalm23 psalms john316 gospel worship angel angels
confess confession iconfess iconfess1 iconfessapp
nigeria nigeria1 naija lagos abuja ibadan enugu kano africa
`)

// ErrPasswordRejected carries the Strength that explains a refusal.
type ErrPasswordRejected struct{ Strength Strength }

func (e *ErrPasswordRejected) Error() string {
	if len(e.Strength.Reasons) > 0 {
		return e.Strength.Reasons[0]
	}
	return "password is not acceptable"
}

// ValidatePassword reports whether a password may be set, using the embedded
// list only. It is the check for paths with no request context (seeding).
// HTTP handlers go through Handler.checkPassword, which adds the stored
// blocklist and the person's own name and email.
func ValidatePassword(password string) error {
	return ValidatePasswordFor(password, PasswordHints{}, false)
}

// ValidatePasswordFor is ValidatePassword with personal hints and the result
// of the database blocklist lookup.
func ValidatePasswordFor(password string, hints PasswordHints, blocked bool) error {
	s := ScorePassword(password, hints, blocked)
	if s.Acceptable {
		return nil
	}
	return &ErrPasswordRejected{Strength: s}
}

// RejectedStrength unwraps the Strength from a ValidatePassword error.
func RejectedStrength(err error) (Strength, bool) {
	var e *ErrPasswordRejected
	if errors.As(err, &e) {
		return e.Strength, true
	}
	return Strength{}, false
}
