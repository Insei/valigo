package str

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/insei/valigo/shared"
)

const (
	alphaUnicodeLocaleKey    = "validation:string:Should contain only Unicode letters"
	alphanumUnicodeLocaleKey = "validation:string:Should contain only Unicode letters and numbers"
	alphaSpaceLocaleKey      = "validation:string:Should contain only ASCII letters and spaces"
	alphanumSpaceLocaleKey   = "validation:string:Should contain only ASCII letters, digits and spaces"
	containsRuneLocaleKey    = "validation:string:Should contain the character %s"
	excludesRuneLocaleKey    = "validation:string:Cannot contain the character %s"
	multibyteLocaleKey       = "validation:string:Should contain a multibyte character"
	printASCIILocaleKey      = "validation:string:Should contain only printable ASCII characters"
)

// AlphaUnicode checks if the string is not empty and has only Unicode letters.
func (i *BaseConfigurator) AlphaUnicode() *BaseConfigurator {
	i.f.Schema("pattern", `^[\p{L}]+$`)
	i.f.CheckMsg(isAlphaUnicode, shared.M("string.alpha_unicode", alphaUnicodeLocaleKey))
	return i
}

// AlphanumUnicode checks if the string is not empty and has only Unicode letters and numbers.
func (i *BaseConfigurator) AlphanumUnicode() *BaseConfigurator {
	i.f.Schema("pattern", `^[\p{L}\p{N}]+$`)
	i.f.CheckMsg(isAlphanumUnicode, shared.M("string.alphanum_unicode", alphanumUnicodeLocaleKey))
	return i
}

// AlphaSpace checks if the string is not empty and has only ASCII letters and spaces.
func (i *BaseConfigurator) AlphaSpace() *BaseConfigurator {
	i.f.Schema("pattern", `^[a-zA-Z ]+$`)
	i.f.CheckMsg(isAlphaSpace, shared.M("string.alpha_space", alphaSpaceLocaleKey))
	return i
}

// AlphanumSpace checks if the string is not empty and has only ASCII letters, digits and spaces.
func (i *BaseConfigurator) AlphanumSpace() *BaseConfigurator {
	i.f.Schema("pattern", `^[a-zA-Z0-9 ]+$`)
	i.f.CheckMsg(isAlphanumSpace, shared.M("string.alphanum_space", alphanumSpaceLocaleKey))
	return i
}

// ContainsRune checks if the string contains char.
func (i *BaseConfigurator) ContainsRune(char rune) *BaseConfigurator {
	if utf8.ValidRune(char) {
		i.f.Schema("pattern", regexp.QuoteMeta(string(char)))
	}
	i.f.CheckMsg(func(v string) bool { return strings.ContainsRune(v, char) },
		shared.M("string.contains_rune", containsRuneLocaleKey, shared.P("rune", string(char))))
	return i
}

// ExcludesRune checks if the string doesn't contain char.
func (i *BaseConfigurator) ExcludesRune(char rune) *BaseConfigurator {
	i.f.CheckMsg(func(v string) bool { return !strings.ContainsRune(v, char) },
		shared.M("string.excludes_rune", excludesRuneLocaleKey, shared.P("rune", string(char))))
	return i
}

// Multibyte checks if the string has a non-ASCII character. An empty string is valid.
func (i *BaseConfigurator) Multibyte() *BaseConfigurator {
	i.f.Schema("pattern", `^$|[^\x00-\x7F]`)
	i.f.CheckMsg(isMultibyte, shared.M("string.multibyte", multibyteLocaleKey))
	return i
}

// PrintASCII checks if the string has only printable ASCII characters, from space to tilde. An empty string is valid.
func (i *BaseConfigurator) PrintASCII() *BaseConfigurator {
	i.f.Schema("pattern", `^[\x20-\x7E]*$`)
	i.f.CheckMsg(isPrintASCII, shared.M("string.print_ascii", printASCIILocaleKey))
	return i
}

func isAlphaUnicode(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func isAlphanumUnicode(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			return false
		}
	}
	return true
}

func isAlphaSpace(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isASCIILetter(s[i]) && s[i] != ' ' {
			return false
		}
	}
	return true
}

func isAlphanumSpace(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isASCIILetter(s[i]) && !isASCIIDigit(s[i]) && s[i] != ' ' {
			return false
		}
	}
	return true
}

func isMultibyte(s string) bool {
	if s == "" {
		return true
	}
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return true
		}
	}
	return false
}

func isPrintASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}
