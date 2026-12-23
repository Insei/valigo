package tags

import "slices"

var supportedRules = map[string]struct{}{
	"-":                    {},
	"alpha":                {},
	"alphanum":             {},
	"ascii":                {},
	"base64":               {},
	"base64url":            {},
	"cidr":                 {},
	"contains":             {},
	"containsany":          {},
	"credit_card":          {},
	"datetime":             {},
	"dive":                 {},
	"e164":                 {},
	"email":                {},
	"endkeys":              {},
	"endsnotwith":          {},
	"endswith":             {},
	"eq":                   {},
	"eq_ignore_case":       {},
	"eqfield":              {},
	"excludes":             {},
	"excludesall":          {},
	"gt":                   {},
	"gte":                  {},
	"gtefield":             {},
	"gtfield":              {},
	"hexadecimal":          {},
	"hexcolor":             {},
	"hostname":             {},
	"hostname_rfc1123":     {},
	"http_url":             {},
	"ip":                   {},
	"ipv4":                 {},
	"ipv6":                 {},
	"iso3166_1_alpha2":     {},
	"iso4217":              {},
	"json":                 {},
	"keys":                 {},
	"latitude":             {},
	"len":                  {},
	"longitude":            {},
	"lowercase":            {},
	"lt":                   {},
	"lte":                  {},
	"ltefield":             {},
	"ltfield":              {},
	"luhn_checksum":        {},
	"mac":                  {},
	"max":                  {},
	"min":                  {},
	"ne":                   {},
	"nefield":              {},
	"number":               {},
	"numeric":              {},
	"omitempty":            {},
	"omitnil":              {},
	"oneof":                {},
	"required":             {},
	"required_if":          {},
	"required_unless":      {},
	"required_with":        {},
	"required_with_all":    {},
	"required_without":     {},
	"required_without_all": {},
	"semver":               {},
	"startswith":           {},
	"startsnotwith":        {},
	"unique":               {},
	"uppercase":            {},
	"url":                  {},
	"uuid":                 {},
}

// SupportedRules returns the go-playground/validator rule names accepted by Tags.
// A name can be supported only for the field types documented in docs/features/tags.md.
func SupportedRules() []string {
	rules := make([]string, 0, len(supportedRules))
	for name := range supportedRules {
		rules = append(rules, name)
	}
	slices.Sort(rules)
	return rules
}
