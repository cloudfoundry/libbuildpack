package libbuildpack

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	semver2 "github.com/Masterminds/semver"
	semver1 "github.com/blang/semver"
)

type versionWithOriginal struct {
	original string
	version  semver1.Version
}
type versionsWithOriginal []versionWithOriginal

func (v versionsWithOriginal) Len() int      { return len(v) }
func (v versionsWithOriginal) Swap(i, j int) { v[i], v[j] = v[j], v[i] }
func (v versionsWithOriginal) Less(i, j int) bool {
	if v[i].version.EQ(v[j].version) {
		// Use the exported comparator for the tie-break so staging resolves
		// the same order the dependency watchers sort by.
		return CompareVersions(v[i].original, v[j].original) < 0
	}
	return v[i].version.LT(v[j].version)
}

// jep322Regex matches numeric JEP 322 style versions: any number of numeric
// fields, optionally followed by a numeric build number, e.g. "21", "21.0.12",
// "21.0.12.1", "21.0.10.0.1", "21.0.12+10" or "21.0.12.1+1".
// See https://openjdk.org/jeps/322.
var jep322Regex = regexp.MustCompile(`^(\d+(?:\.\d+)*)(?:\+(\d+))?$`)

type jep322Version struct {
	fields []int
	build  int // -1 if absent
}

// parseJEP322 parses a numeric JEP 322 style version. It returns false for
// anything else, e.g. versions with pre-release identifiers or non-numeric
// build metadata, which are left to the semver libraries.
func parseJEP322(ver string) (jep322Version, bool) {
	m := jep322Regex.FindStringSubmatch(ver)
	if m == nil {
		return jep322Version{}, false
	}
	parts := strings.Split(m[1], ".")
	v := jep322Version{fields: make([]int, len(parts)), build: -1}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return jep322Version{}, false
		}
		v.fields[i] = n
	}
	if m[2] != "" {
		n, err := strconv.Atoi(m[2])
		if err != nil {
			return jep322Version{}, false
		}
		v.build = n
	}
	return v, true
}

// compareFields compares numeric fields, treating missing fields as zero,
// so it reports "21.0.12" and "21.0.12.0" as equal. compareFieldCount breaks
// such ties; matchesExactJEP322 requires equal counts.
func (a jep322Version) compareFields(b jep322Version) int {
	return compareNumericFields(a.fields, b.fields)
}

// semverCoreFields is the number of numeric fields the semver libraries compare
// (major, minor, patch). Shorter versions are zero-padded up to it; JEP 322
// fields beyond it stay significant even when zero.
const semverCoreFields = 3

// compareFieldCount breaks a tie between numeric field lists that compare
// equal. Up to semverCoreFields fields are zero-padded, so "1.2" and "1.2.0"
// are equal, matching semver, depwatcher-go and the Ruby task. Fields beyond
// semverCoreFields are significant even when zero, so "21.0.12" < "21.0.12.0".
func compareFieldCount(a, b []int) int {
	la, lb := len(a), len(b)
	if la < semverCoreFields {
		la = semverCoreFields
	}
	if lb < semverCoreFields {
		lb = semverCoreFields
	}
	return compareInts(la, lb)
}

// compareJEP322 is the tie-breaker for versions that are equal according to
// semver. It orders two numeric JEP 322 versions by all numeric fields
// (missing fields are zero), then by numeric build number
// (absent < +1 < +2), and finally by the number of fields beyond the third,
// so that "1.2" equals "1.2.0" while "21.0.12" < "21.0.12.0". Other versions
// (e.g. with non-numeric build metadata such as "21.0.12+foo") are equal to
// each other and sort before numeric JEP 322 versions, keeping the ordering
// transitive.
func compareJEP322(a, b string) int {
	va, okA := parseJEP322(a)
	vb, okB := parseJEP322(b)
	if !okA || !okB {
		switch {
		case okA:
			return 1
		case okB:
			return -1
		default:
			return 0
		}
	}
	if c := va.compareFields(vb); c != 0 {
		return c
	}
	if va.build != vb.build {
		if va.build < vb.build {
			return -1
		}
		return 1
	}
	return compareFieldCount(va.fields, vb.fields)
}

// trimVersionPrefix removes a single leading "v", which dependency sources use
// interchangeably ("v1.2.3" vs "1.2.3"). Only CompareVersions applies it, so
// the exact-match and constraint parsers keep requiring the bare form.
func trimVersionPrefix(ver string) string {
	return strings.TrimPrefix(ver, "v")
}

// CompareVersions compares two version strings and returns -1 when a < b, 0
// when a and b are equal and 1 when a > b.
//
// Two numeric JEP 322 versions (any number of numeric fields and an optional
// numeric build number) are compared with JEP 322 ordering, so
// "21.0.12" < "21.0.12+1" < "21.0.12.1+1". Missing fields are zero, so "1.2"
// equals "1.2.0", while extra fields beyond the third are significant even when
// zero, so "21.0.12" < "21.0.12.0".
//
// Everything else falls back to permissive semver-like ordering: numeric
// fields are compared one by one and trailing metadata is ordered as a
// pre-release, so "3.13.0a1" and "25.5.0-1371" sort before their release while
// "20240101_RC1" sorts before "20240101_RC2". Numbers inside metadata compare
// numerically, so "3.13.0rc9" sorts before "3.13.0rc10".
//
// An optional leading "v" is ignored, so "v21.0.12+10" equals "21.0.12+10".
// Versions that do not start with a numeric field have no defined ordering:
// they sort before every parseable version, and against each other as strings.
//
// This is the ordering used by the dependency watchers and, as the tie-break
// for versions that are equal according to semver, by FindMatchingVersion, so
// watcher and staging resolve versions the same way.
func CompareVersions(a, b string) int {
	// Trim before parsing so the optional prefix cannot change which ordering
	// path a version takes: "v21.0.12+10" must be a JEP 322 build like
	// "21.0.12+10", not a loose pre-release.
	verA, verB := trimVersionPrefix(a), trimVersionPrefix(b)

	ja, okJA := parseJEP322(verA)
	jb, okJB := parseJEP322(verB)
	if okJA && okJB {
		return compareInts(compareJEP322(verA, verB), 0)
	}

	va, okA := parseLooseVersion(verA)
	vb, okB := parseLooseVersion(verB)
	switch {
	case !okA && !okB:
		return strings.Compare(a, b)
	case !okA:
		// Keep unparsable versions below every parseable one so that sorting
		// and "latest wins" resolution can never select them.
		return -1
	case !okB:
		return 1
	}

	if c := compareNumericFields(va.fields, vb.fields); c != 0 {
		return c
	}

	rankA, rankB := looseRank(ja, okJA, va), looseRank(jb, okJB, vb)
	if rankA != rankB {
		return compareInts(rankA, rankB)
	}

	switch rankA {
	case looseBuild:
		return compareInts(ja.build, jb.build)
	case loosePrerelease:
		return compareLoosePrerelease(va.metadata, vb.metadata)
	default:
		// Release versions that only differ in the number of fields, e.g.
		// "21.0.12" < "21.0.12.0", while "1.2" equals "1.2.0".
		return compareFieldCount(va.fields, vb.fields)
	}
}

// Ranks of a version within the same numeric fields. A pre-release sorts
// before the release, and a JEP 322 build number sorts after it.
const (
	loosePrerelease = iota
	looseRelease
	looseBuild
)

// looseVersion is a permissive semver interpretation used as the fallback in
// CompareVersions. It accepts an optional "v" prefix, any number of numeric
// fields and arbitrary trailing metadata, which covers versions published by
// dependency sources that are not valid semver, e.g. "3.13.0a1",
// "8.2.1alpha1", "1.2.3.4" and "20240101_RC1".
type looseVersion struct {
	fields   []int
	metadata string
}

var looseVersionRegex = regexp.MustCompile(`^v?(\d+(?:\.\d+)*)(.*)$`)

func parseLooseVersion(ver string) (looseVersion, bool) {
	m := looseVersionRegex.FindStringSubmatch(ver)
	if m == nil {
		return looseVersion{}, false
	}
	parts := strings.Split(m[1], ".")
	v := looseVersion{fields: make([]int, len(parts)), metadata: m[2]}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return looseVersion{}, false
		}
		v.fields[i] = n
	}
	return v, true
}

func looseRank(jep jep322Version, isJEP bool, v looseVersion) int {
	if isJEP && jep.build >= 0 {
		return looseBuild
	}
	if v.metadata != "" {
		return loosePrerelease
	}
	return looseRelease
}

// compareNumericFields compares numeric fields one by one, treating missing
// fields as zero ("21.0.12" equals "21.0.12.0").
func compareNumericFields(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return compareInts(x, y)
		}
	}
	return 0
}

// compareLoosePrerelease compares pre-release identifiers according to semver
// 2.0.0 section 11.4: numeric identifiers compare numerically, numeric
// identifiers sort before alphanumeric ones, alphanumeric identifiers compare
// lexically except that embedded numbers compare numerically, and a shorter
// identifier list sorts first when all its identifiers are equal. The numeric
// comparison covers permissive versions that put the build number in the
// suffix ("3.13.0rc9" < "3.13.0rc10"), which plain lexical ordering gets wrong.
func compareLoosePrerelease(a, b string) int {
	a = strings.TrimPrefix(a, "-")
	b = strings.TrimPrefix(b, "-")

	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")

	for i := 0; i < len(aParts) && i < len(bParts); i++ {
		aNum, aIsNum := parseNumeric(aParts[i])
		bNum, bIsNum := parseNumeric(bParts[i])
		switch {
		case aIsNum && bIsNum:
			if aNum != bNum {
				return compareInts(aNum, bNum)
			}
		case aIsNum:
			return -1
		case bIsNum:
			return 1
		default:
			if c := compareAlphanumeric(aParts[i], bParts[i]); c != 0 {
				return c
			}
		}
	}

	return compareInts(len(aParts), len(bParts))
}

// compareAlphanumeric compares two non-numeric pre-release identifiers
// bytewise, except that runs of digits compare numerically ("rc9" < "rc10").
// Ties between numerically equal runs are broken by the number of leading
// zeros, keeping the comparison a total order.
func compareAlphanumeric(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		if !isDigit(a[0]) || !isDigit(b[0]) {
			if a[0] != b[0] {
				return compareInts(int(a[0]), int(b[0]))
			}
			a, b = a[1:], b[1:]
			continue
		}

		aRun, aRest := splitDigitRun(a)
		bRun, bRest := splitDigitRun(b)
		if c := compareDigitRuns(aRun, bRun); c != 0 {
			return c
		}
		a, b = aRest, bRest
	}
	return compareInts(len(a), len(b))
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

// splitDigitRun splits s into a leading run of digits and the remainder.
func splitDigitRun(s string) (string, string) {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return s[:i], s[i:]
}

// compareDigitRuns compares two runs of digits by numeric value without
// converting to an integer, so arbitrarily long runs cannot overflow.
func compareDigitRuns(a, b string) int {
	aSignificant := strings.TrimLeft(a, "0")
	bSignificant := strings.TrimLeft(b, "0")
	if len(aSignificant) != len(bSignificant) {
		return compareInts(len(aSignificant), len(bSignificant))
	}
	if c := strings.Compare(aSignificant, bSignificant); c != 0 {
		return c
	}
	// Same value: sort fewer leading zeros first so the order is total.
	return compareInts(len(a), len(b))
}

func parseNumeric(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

func compareInts(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// normalizeSemver truncates a numeric JEP 322 version with more than three
// fields (e.g. "21.0.12.1", "21.0.12.1+1" or "21.0.10.0.1") to its first three
// fields ("21.0.12") so that the semver libraries can parse it. The original
// string is preserved separately for output and ordering (see compareJEP322).
// All other strings, including 3-part versions with build metadata
// ("21.0.12+10") and pre-release versions ("8.0.100-preview.7.23376.3"), are
// returned unchanged.
func normalizeSemver(ver string) string {
	if v, ok := parseJEP322(ver); ok && len(v.fields) > 3 {
		return fmt.Sprintf("%d.%d.%d", v.fields[0], v.fields[1], v.fields[2])
	}
	return ver
}

// isExactJEP322Constraint reports whether constraint is an exact numeric
// version that the semver libraries cannot handle correctly as a constraint:
// more than three fields ("21.0.12.1") or an explicit build number
// ("21.0.12+10", "21.0.12.1+1").
func isExactJEP322Constraint(constraint string) (jep322Version, bool) {
	v, ok := parseJEP322(constraint)
	if !ok || (len(v.fields) <= 3 && v.build < 0) {
		return jep322Version{}, false
	}
	return v, true
}

// matchesExactJEP322 reports whether ver equals the exact constraint c. The
// numeric fields must be identical, including their number ("21.0.12.0" does
// not match "21.0.12"). Without a build number in the constraint any build
// matches ("21.0.12.1" matches "21.0.12.1+1" and "21.0.12.1+2"); with one,
// the build must be equal.
func matchesExactJEP322(c jep322Version, ver string) bool {
	v, ok := parseJEP322(ver)
	if !ok || len(v.fields) != len(c.fields) || v.compareFields(c) != 0 {
		return false
	}
	return c.build < 0 || v.build == c.build
}

// matchExactJEP322 returns all versions matching the exact constraint, see
// matchesExactJEP322.
func matchExactJEP322(constraint string, c jep322Version, versions []string) ([]string, error) {
	var matched []string
	for _, ver := range versions {
		if matchesExactJEP322(c, ver) {
			matched = append(matched, ver)
		}
	}
	if len(matched) == 0 {
		return []string{}, fmt.Errorf("no match found for %s in %v", constraint, versions)
	}
	sort.SliceStable(matched, func(i, j int) bool {
		return CompareVersions(matched[i], matched[j]) < 0
	})
	return matched, nil
}

func FindMatchingVersion(constraint string, versions []string) (string, error) {
	vs, err := FindMatchingVersions(constraint, versions)
	if err != nil {
		return "", err
	}
	return vs[len(vs)-1], nil
}

func FindMatchingVersions(constraint string, versions []string) ([]string, error) {
	// Short-circuit: exact JEP 322 version constraint. Neither blang/semver nor
	// Masterminds/semver accept more than three fields, and both ignore build
	// metadata when comparing.
	if c, ok := isExactJEP322Constraint(constraint); ok {
		return matchExactJEP322(constraint, c, versions)
	}

	matchedVersions, err := matchSemver1(constraint, versions)
	if err == nil {
		return matchedVersions, nil
	}

	return matchSemver2(constraint, versions)
}

func matchSemver1(constraint string, versions []string) ([]string, error) {
	var depVersions versionsWithOriginal
	versionConstraint, err := semver1.ParseRange(constraint)
	if err != nil {
		return []string{}, err
	}

	for _, ver := range versions {
		depVersion, err := semver1.Parse(normalizeSemver(ver))
		if err != nil {
			return []string{}, err
		}

		if versionConstraint(depVersion) {
			depVersions = append(depVersions, versionWithOriginal{
				original: ver,
				version:  depVersion,
			})
		}
	}

	if len(depVersions) != 0 {
		sort.Sort(depVersions)
		var vs []string
		for _, depV := range depVersions {
			vs = append(vs, depV.original)
		}
		return vs, nil
	}

	return []string{}, fmt.Errorf("no match found for %s in %v", constraint, versions)
}

func matchSemver2(constraint string, versions []string) ([]string, error) {
	type versionEntry struct {
		original string
		parsed   *semver2.Version
	}
	var depVersions []versionEntry
	versionConstraint, err := semver2.NewConstraint(constraint)
	if err != nil {
		return []string{}, err
	}

	for _, ver := range versions {
		depVersion, err := semver2.NewVersion(normalizeSemver(ver))
		if err != nil {
			return []string{}, err
		}

		if versionConstraint.Check(depVersion) {
			depVersions = append(depVersions, versionEntry{
				original: ver,
				parsed:   depVersion,
			})
		}
	}

	if len(depVersions) != 0 {
		sort.Slice(depVersions, func(i, j int) bool {
			if depVersions[i].parsed.Equal(depVersions[j].parsed) {
				return CompareVersions(depVersions[i].original, depVersions[j].original) < 0
			}
			return depVersions[i].parsed.LessThan(depVersions[j].parsed)
		})
		var vs []string
		for _, e := range depVersions {
			vs = append(vs, e.original)
		}
		return vs, nil
	}

	return []string{}, fmt.Errorf("no match found for %s in %v", constraint, versions)
}
