// Package version parses and orders Goose's release tags, and reads the names of builds
// linked with "gander link".
//
// Tags look like v2026.4, v1.2.3 or v2.0-rc1. Numeric parts compare as numbers, and a
// release with a suffix sorts below the same release without one.
package version

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
)

// Version is one parsed release tag, or the name of a build linked with "gander link".
// Versions compare equal with == exactly when their tags or names are the same.
type Version struct {
	tag  string // canonical, always starting with "v"; or a linked build's name
	link bool
}

// Parse reads a tag, with or without its leading "v". It accepts exactly
// v?N(.N)*(-[0-9A-Za-z.]+)?, which also rules out "/" and "..", so a parsed
// version is always safe to use as a file name.
func Parse(s string) (Version, error) {
	rest := strings.TrimPrefix(s, "v")
	if _, _, ok := split(rest); !ok {
		return Version{}, invalid(s)
	}
	return Version{tag: "v" + rest}, nil
}

// ParseLink reads the name of a build of Goose linked with "gander link", such as
// master. A name is lowercase letters, digits and "-", starting with a letter, so it's
// safe to use as a file name. Lowercase only, because macOS and Windows file systems
// would take master and Master for the same link. It can't be "latest" or start like a
// tag (v and a digit), so a name never stands for a release.
func ParseLink(s string) (Version, error) {
	if s == "latest" || len(s) > 1 && s[0] == 'v' && isDigit(s[1]) {
		return Version{}, fmt.Errorf("%q would read as a release, so it can't name a linked build; pick a name such as master", s)
	}
	if s == "" || s[0] < 'a' || s[0] > 'z' || strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
		return Version{}, fmt.Errorf("%q can't name a linked build; a name is lowercase letters, digits and \"-\", starting with a letter, such as master", s)
	}
	if windowsDevice(s) {
		return Version{}, fmt.Errorf("%q is a device on Windows, so it can't name a linked build; pick a name such as master", s)
	}
	return Version{tag: s, link: true}, nil
}

// windowsDevice reports whether s is a name Windows keeps for a device. Windows 10 reads
// links\con as the console, so reading that link would wait for typing. Refused
// everywhere, so a pin that works on one machine works on all.
func windowsDevice(s string) bool {
	switch s {
	case "con", "prn", "aux", "nul":
		return true
	}
	return len(s) == 4 && (s[:3] == "com" || s[:3] == "lpt") && isDigit(s[3])
}

// ParseAny reads a release tag or a linked build's name: anything goose can be asked
// to use.
func ParseAny(s string) (Version, error) {
	if v, err := Parse(s); err == nil {
		return v, nil
	}
	if v, err := ParseLink(s); err == nil {
		return v, nil
	}
	return Version{}, fmt.Errorf("%q is not a Goose version or a linked build's name; versions look like v2026.4", s)
}

// split breaks a tag without its "v" into its numeric parts and suffix.
func split(rest string) (nums []uint64, suffix string, ok bool) {
	numPart, suffix, hasSuffix := strings.Cut(rest, "-")
	if (hasSuffix && !validSuffix(suffix)) || numPart == "" {
		return nil, "", false
	}
	for p := range strings.SplitSeq(numPart, ".") {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return nil, "", false
		}
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return nil, "", false
		}
		nums = append(nums, n)
	}
	return nums, suffix, true
}

func (v Version) parts() ([]uint64, string) {
	nums, suffix, _ := split(strings.TrimPrefix(v.tag, "v"))
	return nums, suffix
}

// MustParse is Parse for tags known to be valid, such as test fixtures.
func MustParse(s string) Version {
	v, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

func validSuffix(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '.':
		default:
			return false
		}
	}
	return true
}

func invalid(s string) error {
	return fmt.Errorf("%q is not a Goose version; versions look like v2026.4", s)
}

// String returns the tag, always with its "v", or the linked build's name.
func (v Version) String() string { return v.tag }

// IsLink reports whether v names a linked build rather than a release.
func (v Version) IsLink() bool { return v.link }

// IsZero reports whether v is the zero Version.
func (v Version) IsZero() bool { return v.tag == "" }

// Suffix returns what follows the "-" in the tag, or "".
func (v Version) Suffix() string {
	_, suffix := v.parts()
	return suffix
}

// Compare orders release tags a and b, returning -1, 0 or +1. Numeric parts compare as
// numbers, missing parts count as zero, a suffix sorts below its release, and suffixes
// compare naturally (rc9 before rc10). Tags that are still equal, such as v1.2 and
// v1.2.0, fall back to comparing the strings, so only identical tags compare equal.
func Compare(a, b Version) int {
	an, as := a.parts()
	bn, bs := b.parts()
	for i := range max(len(an), len(bn)) {
		if c := cmp.Compare(part(an, i), part(bn, i)); c != 0 {
			return c
		}
	}
	switch {
	case as == "" && bs != "":
		return 1
	case as != "" && bs == "":
		return -1
	}
	if c := naturalCompare(as, bs); c != 0 {
		return c
	}
	return strings.Compare(a.tag, b.tag)
}

func part(nums []uint64, i int) uint64 {
	if i < len(nums) {
		return nums[i]
	}
	return 0
}

// naturalCompare compares runs of digits as numbers and everything else byte by byte.
func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		ad, bd := isDigit(a[0]), isDigit(b[0])
		if ad && bd {
			ra, rb := digitRun(a), digitRun(b)
			na, nb := strings.TrimLeft(ra, "0"), strings.TrimLeft(rb, "0")
			if c := cmp.Compare(len(na), len(nb)); c != 0 {
				return c
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			a, b = a[len(ra):], b[len(rb):]
			continue
		}
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func digitRun(s string) string {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return s[:i]
}
