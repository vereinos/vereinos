package supervisor

import (
	"regexp"
	"slices"
	"strings"

	"github.com/vereinos/vereinos/core/internal/sshsig"
)

// publisherPattern is the form of the name of a publisher other than
// vereinos (validPublisher). The core and the surface keep copies; keep
// them the same (TestPublisherPatternCopies).
var publisherPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}[a-z0-9]$`)

// validPublisher reports whether p may name a publisher other than
// vereinos: the form of publisherPattern, and nothing that starts like
// vereinos, so no line of /etc can speak for it.
func validPublisher(p string) bool {
	return publisherPattern.MatchString(p) && !strings.HasPrefix(p, catalogPublisher)
}

// publisherNamespace is the namespace the catalogs of publisher p are
// signed for.
func publisherNamespace(p string) string { return catalogNamespace + "-" + p }

// parsePublisherSigners reads the allowed_signers of the administration
// (/etc/vereinos/allowed_signers): like sshsig.ParseAllowedSigners, but a line
// counts only with exactly one principal that is a publisher name and
// exactly its namespace vereinos-catalog-<principal>. So a key there never
// signs for vereinos or for another publisher.
func parsePublisherSigners(data []byte) ([]sshsig.Signer, []sshsig.Problem) {
	parsed, problems := sshsig.ParseAllowedSigners(data)
	var signers []sshsig.Signer
	for _, s := range parsed {
		if reason := publisherSignerProblem(s); reason != "" {
			problems = append(problems, sshsig.Problem{Line: s.Line, Reason: reason})
			continue
		}
		signers = append(signers, s)
	}
	slices.SortStableFunc(problems, func(a, b sshsig.Problem) int { return a.Line - b.Line })
	return signers, problems
}

func publisherSignerProblem(s sshsig.Signer) string {
	switch {
	case len(s.Principals) != 1:
		return "more than one principal"
	case !validPublisher(s.Principals[0]):
		return "principal is not a publisher name"
	case len(s.Namespaces) != 1:
		return "more than one namespace"
	case s.Namespaces[0] != publisherNamespace(s.Principals[0]):
		return "namespace is not vereinos-catalog-<principal>"
	}
	return ""
}
