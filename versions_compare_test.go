package libbuildpack_test

import (
	"sort"

	bp "github.com/cloudfoundry/libbuildpack"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// versionOrderingCorpus contains every version shape that appears in the
// buildpack manifests and the JEP 322 ordering issues, so the property checks
// below cover production input and not just hand-picked pairs.
var versionOrderingCorpus = []string{
	"1", "1.0.0", "1.2", "v1.2", "1.2.0", "1.2.3", "v1.2.3",
	"1.2.3-alpha.9", "1.2.3-alpha.10",
	"1.2.3-alpha.1+build", "1.2.3-alpha.2",
	"1.27.1", "1.27.1.2", "1.27.2",
	"3.13.0a1", "3.13.0a9", "3.13.0a10", "3.13.0rc9", "3.13.0rc10", "3.13.0",
	"8.2.1alpha1", "8.2.1beta9", "8.2.1beta10", "8.2.1",
	"8.0.100-preview.7.23376.3", "8.0.100-preview.7.23376.3+sha", "8.0.100-preview.7.23376.4", "8.0.100",
	"17.0.20", "17.0.20.1", "17.0.20.2", "17.0.21",
	"21.0.9", "21.0.10",
	"21.0.10.0.1", "21.0.10.0.10", "21.0.10.1",
	"21.0.12", "21.0.12.0", "21.0.12.0+1", "21.0.12+0", "21.0.12+9", "21.0.12+10",
	"21.0.12.1", "21.0.12.1+1", "21.0.12.1+10", "21.0.12.2+1",
	"21.0.12+10b", "21.0.12++10", "21.0.12+-1", "v21.0.12+10",
	"25.5.0-1371", "25.5.0",
	"20240101_RC1", "20240101_RC2", "20240101_RC9", "20240102_RC1",
	"abc",
}

var _ = Describe("CompareVersions", func() {
	DescribeTable("orders older before newer",
		func(older, newer string) {
			Expect(bp.CompareVersions(older, newer)).To(Equal(-1),
				"expected %q < %q", older, newer)
			Expect(bp.CompareVersions(newer, older)).To(Equal(1),
				"expected %q > %q", newer, older)
		},
		Entry("major version", "1.2.3", "2.0.0"),
		Entry("minor version", "1.2.3", "1.3.0"),
		Entry("patch version", "1.2.3", "1.2.4"),
		Entry("missing fields are zero", "1.2", "1.2.1"),
		Entry("JEP 322 numeric field", "21.0.9", "21.0.10"),

		Entry("build number ranks above bare version", "21.0.12", "21.0.12+0"),
		Entry("builds compare numerically", "21.0.12+9", "21.0.12+10"),
		Entry("build-only rebuild of a 4-part version", "21.0.12.1", "21.0.12.1+1"),
		Entry("build of a 4-part version compares numerically", "21.0.12.1+9", "21.0.12.1+10"),
		Entry("monthly patch after quarterly build", "21.0.12+10", "21.0.12.1"),
		Entry("monthly rebuild before next monthly patch", "21.0.12.1+10", "21.0.12.2+1"),
		Entry("monthly patch before next quarterly", "21.0.12.2+1", "21.0.13+1"),

		Entry("extra JEP 322 fields", "17.0.20", "17.0.20.1"),
		Entry("extra fields compare numerically", "17.0.20.1", "17.0.20.2"),
		Entry("fewer extra fields first", "21.0.10.0.1", "21.0.10.1"),
		Entry("SapMachine fields compare numerically", "21.0.10.0.9", "21.0.10.0.10"),
		Entry("SapMachine fields", "21.0.10", "21.0.10.0.1"),
		Entry("non-JRE 4-part version", "1.27.1", "1.27.1.2"),
		Entry("non-JRE 4-part version before next patch", "1.27.1.2", "1.27.2"),

		Entry("appdynamics build suffix", "25.5.0-1371", "25.5.0"),
		Entry("date versions compare as strings", "20240101_RC1", "20240101_RC2"),
		Entry("date versions compare by date", "20240101_RC9", "20240102_RC1"),
		Entry("unparsable versions sort before parseable ones", "abc", "1.2"),
		Entry("non-numeric build metadata is not a build number", "21.0.12+10b", "21.0.12"),
		Entry("signed suffix is not a build number", "21.0.12+-1", "21.0.12"),
		Entry("double plus suffix is not a build number", "21.0.12++10", "21.0.12+0"),

		Entry("prerelease before release", "8.0.100-preview.7.23376.3", "8.0.100"),
		Entry("python prerelease before release", "3.13.0a1", "3.13.0"),
		Entry("alpha suffix before release", "8.2.1alpha1", "8.2.1"),
		Entry("prerelease identifiers compare numerically", "1.2.3-alpha.9", "1.2.3-alpha.10"),
		Entry("numbers inside a pre-release word compare numerically", "3.13.0rc9", "3.13.0rc10"),
		Entry("numbers inside an alpha suffix compare numerically", "3.13.0a9", "3.13.0a10"),
		Entry("numbers inside a beta suffix compare numerically", "8.2.1beta9", "8.2.1beta10"),
		Entry("build metadata does not affect pre-release ordering", "1.2.3-alpha.1+build", "1.2.3-alpha.2"),
		Entry("build metadata does not affect numeric pre-release ordering", "8.0.100-preview.7.23376.3+sha", "8.0.100-preview.7.23376.4"),
		Entry("bare pre-release sorts after build metadata", "1.2.3-alpha.1+build", "1.2.3-alpha.1"),

		Entry("extra zero field is significant", "21.0.12", "21.0.12.0"),
		Entry("build number outranks explicit zero extra field", "21.0.12.0+1", "21.0.12+10"),
	)

	DescribeTable("reports equal versions",
		func(a, b string) {
			Expect(bp.CompareVersions(a, b)).To(Equal(0), "expected %q == %q", a, b)
			Expect(bp.CompareVersions(b, a)).To(Equal(0), "expected %q == %q", b, a)
		},
		Entry("identical versions", "1.2.3", "1.2.3"),
		Entry("optional v prefix", "v1.2.3", "1.2.3"),
		Entry("identical prereleases", "1.2.3-alpha.1", "1.2.3-alpha.1"),
		Entry("three fields are zero padded", "1.2", "1.2.0"),
		Entry("one and three fields are zero padded", "1", "1.0.0"),
		Entry("v prefix with a JEP 322 build", "v21.0.12+10", "21.0.12+10"),
		Entry("v prefix with extra JEP 322 fields", "v21.0.12.1", "21.0.12.1"),
	)

	DescribeTable("is the ordering used by FindMatchingVersion",
		func(constraint, expected string, versions []string) {
			ver, err := bp.FindMatchingVersion(constraint, versions)
			Expect(err).NotTo(HaveOccurred())
			Expect(ver).To(Equal(expected))
		},
		// "21.0.12" and "21.0.12+foo" are equal according to semver; the
		// shared comparator resolves them deterministically.
		Entry("JEP version against non-numeric build metadata", "21.x",
			"21.0.12", []string{"21.0.12+foo", "21.0.12"}),
		Entry("semver-equal build metadata in the blang/semver path", "1.2.x",
			"1.2.3+b", []string{"1.2.3+b", "1.2.3+a"}),
		Entry("semver-equal build metadata in the Masterminds/semver path", "^1.2.0",
			"1.2.3+b", []string{"1.2.3+b", "1.2.3+a"}),
		Entry("numeric pre-release words in the blang/semver path", "1.2.x",
			"1.2.3-rc10", []string{"1.2.3-rc9", "1.2.3-rc10"}),
		Entry("numeric pre-release words in the Masterminds/semver path", "^1.2.3-0",
			"1.2.3-rc10", []string{"1.2.3-rc9", "1.2.3-rc10"}),
		Entry("numeric pre-release identifiers in the blang/semver path", "1.2.x",
			"1.2.3-alpha.10", []string{"1.2.3-alpha.9", "1.2.3-alpha.10"}),
		Entry("numeric pre-release identifiers in the Masterminds/semver path", "^1.2.3-0",
			"1.2.3-alpha.10", []string{"1.2.3-alpha.9", "1.2.3-alpha.10"}),
	)

	It("returns matches sorted by CompareVersions on every constraint path", func() {
		cases := []struct {
			constraint string
			versions   []string
		}{
			{
				// blang/semver path, natural numeric pre-release and identifier order.
				constraint: "1.x",
				versions: []string{
					"1.2.3-rc9", "1.2.3-rc10",
					"1.2.3-alpha.9", "1.2.3-alpha.10",
					"1.2.3",
				},
			},
			{
				// blang/semver path, build metadata and combined pre-release metadata.
				constraint: "1.x",
				versions: []string{
					"1.2.3+b", "1.2.3+a",
					"1.2.3-alpha.1+build", "1.2.3-alpha.2",
				},
			},
			{
				// Masterminds/semver path with pre-release identifiers.
				constraint: "^1.2.3-0",
				versions: []string{
					"1.2.3-rc9", "1.2.3-rc10",
					"1.2.3-alpha.9", "1.2.3-alpha.10",
					"1.2.3-alpha.1+build", "1.2.3-alpha.2",
				},
			},
			{
				// Masterminds/semver path with preview versions and build metadata.
				constraint: "~8.0.100-0",
				versions: []string{
					"8.0.100-preview.7.23376.3+sha",
					"8.0.100-preview.7.23376.3",
					"8.0.100-preview.7.23376.4",
				},
			},
			{
				// JEP 322 numeric fields, builds and trailing zero fields.
				constraint: "21.x",
				versions: []string{
					"21.0.12", "21.0.12.0", "21.0.12.0+1",
					"21.0.12+0", "21.0.12+10", "21.0.12.1+1",
				},
			},
		}

		for _, tc := range cases {
			expected := append([]string(nil), tc.versions...)
			sort.SliceStable(expected, func(i, j int) bool {
				return bp.CompareVersions(expected[i], expected[j]) < 0
			})

			actual, err := bp.FindMatchingVersions(tc.constraint, tc.versions)
			Expect(err).NotTo(HaveOccurred(), "constraint %q", tc.constraint)
			Expect(actual).To(Equal(expected), "FindMatchingVersions wrong order for %q", tc.constraint)

			best, err := bp.FindMatchingVersion(tc.constraint, tc.versions)
			Expect(err).NotTo(HaveOccurred(), "constraint %q", tc.constraint)
			Expect(best).To(Equal(expected[len(expected)-1]),
				"FindMatchingVersion disagrees with CompareVersions for %q", tc.constraint)
		}
	})

	It("falls back to string comparison for unparsable versions", func() {
		Expect(bp.CompareVersions("abc", "abd")).To(Equal(-1))
		Expect(bp.CompareVersions("abd", "abc")).To(Equal(1))
		Expect(bp.CompareVersions("abc", "abc")).To(Equal(0))
	})

	It("is antisymmetric and transitive over the corpus", func() {
		sign := func(n int) int {
			switch {
			case n < 0:
				return -1
			case n > 0:
				return 1
			}
			return 0
		}

		for _, a := range versionOrderingCorpus {
			for _, b := range versionOrderingCorpus {
				Expect(sign(bp.CompareVersions(a, b))).To(Equal(-sign(bp.CompareVersions(b, a))),
					"antisymmetry failed for %q and %q", a, b)

				for _, c := range versionOrderingCorpus {
					if sign(bp.CompareVersions(a, b)) <= 0 && sign(bp.CompareVersions(b, c)) <= 0 {
						Expect(sign(bp.CompareVersions(a, c))).To(BeNumerically("<=", 0),
							"transitivity failed for %q <= %q <= %q", a, b, c)
					}
				}
			}
		}
	})
})
