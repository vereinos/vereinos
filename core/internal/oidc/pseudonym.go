package oidc

// memberPseudonymInfo is the HKDF label of the key behind the member
// pseudonyms. It must never change, and it differs from pairwiseInfo so a
// pseudonym never equals a subject.
const memberPseudonymInfo = "vereinos member pseudonym v1"

// MemberPseudonym returns the pseudonym of memberID for the module
// moduleID, the same at every call: what a module sees of a member,
// whether the member has an account or not
// (base64url(HMAC-SHA256(k, module_id ‖ 0x00 ‖ member_id)), 43 characters).
// The core stores no mapping; another module gets another value.
func (p *Provider) MemberPseudonym(moduleID, memberID string) string {
	return pairwise(p.memberKey, moduleID, memberID)
}
