package modules

// Origins of an installed module as the supervisor stores and reports them
// (Status.Origin); "" when it stored none.
const (
	// OriginCatalog: from the catalog, the image checked by its digest.
	OriginCatalog = "catalog"
	// OriginManual: installed by hand on the server.
	OriginManual = "manual"
	// OriginUnverified: from a catalog, but the image was not checked.
	OriginUnverified = "unverified"
)

// Origins of a module in the answer of Prefix ("origin"): what the pages
// may say about where the installed version comes from.
const (
	// ShownProject: from the catalog of the project.
	ShownProject = "project"
	// ShownPublisher: from the catalog of another publisher.
	ShownPublisher = "publisher"
	// ShownManual: installed by hand on the server.
	ShownManual = "manual"
	// ShownUnknown: VereinOS cannot check where it comes from.
	ShownUnknown = "unknown"
)

func storedOrigin(s string) string {
	switch s {
	case "", OriginCatalog, OriginManual, OriginUnverified:
		return s
	}
	return OriginUnverified
}

// shownOrigin is the origin of s for people. Only a module without a
// stored origin (installed before the supervisor stored one) counts by its
// digest: published are the images the project is known to have published,
// by module. A stored origin always wins over the digest.
func shownOrigin(s Status, published map[string]map[string]bool) string {
	switch {
	case s.Publisher == "":
		return ShownUnknown
	case s.Publisher != PublisherVereinOS:
		return ShownPublisher
	case s.Origin == OriginCatalog, s.Origin == "" && published[s.ID][s.Digest]:
		return ShownProject
	case s.Origin == OriginManual:
		return ShownManual
	}
	return ShownUnknown
}
