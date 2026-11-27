package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// The organisation and member data of the test core for the fees
// (modules/beitraege): departments with fee types, the member register
// and the memberships (sdk/kern-erreichen.md, vos-departments.v1,
// vos-register.v1, vos-memberships.v1). Every name is made up, nothing
// comes from a real club. The data is fixed: the flows of the browser
// check (web/e2e/flows/beitraege) count on it, and as all four projects
// share one module, each takes its own members and years.

// Department is an entry of vos-departments.v1.
type Department struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parent_id"`
	Key      string  `json:"key"`
	Name     string  `json:"name"`
}

// FeeType is a fee type of vos-departments.v1.
type FeeType struct {
	ID           string `json:"id"`
	DepartmentID string `json:"department_id"`
	Key          string `json:"key"`
	Name         string `json:"name"`
}

// RegisterMember is an entry of vos-register.v1.
type RegisterMember struct {
	Member       string  `json:"member"`
	GivenName    string  `json:"given_name"`
	FamilyName   string  `json:"family_name"`
	JoinedOn     string  `json:"joined_on"`
	LeftOn       *string `json:"left_on"`
	MemberNumber *string `json:"member_number"`
	Sub          *string `json:"sub"`
}

// Membership is an entry of vos-memberships.v1.
type Membership struct {
	Member       string  `json:"member"`
	DepartmentID string  `json:"department_id"`
	FeeTypeID    *string `json:"fee_type_id"`
	StartedOn    string  `json:"started_on"`
	EndedOn      *string `json:"ended_on"`
}

// The departments and fee types, sorted by id like the core.
var (
	departments = []Department{
		{ID: "dep-haupt", Key: "hauptverein", Name: "Hauptverein"},
		{ID: "dep-tennis", Key: "tennis", Name: "Tennis"},
	}
	feeTypes = []FeeType{
		{ID: "ft-erw", DepartmentID: "dep-haupt", Key: "erwachsene", Name: "Erwachsene"},
		{ID: "ft-jug", DepartmentID: "dep-haupt", Key: "jugend", Name: "Jugend"},
		{ID: "ft-tennis", DepartmentID: "dep-tennis", Key: "tennis", Name: "Tennis"},
	}
)

// memberNames are the made-up members of the register, in the order of
// their member numbers 1001…
var memberNames = [][2]string{
	{"Ida", "Apfel"}, {"Jonas", "Birnbaum"}, {"Karla", "Kirsch"}, {"Lukas", "Pflaume"},
	{"Mia", "Quitte"}, {"Noah", "Holunder"}, {"Olga", "Hagebutte"}, {"Paul", "Mispel"},
	{"Rosa", "Schlehe"}, {"Sven", "Eberesche"}, {"Tilda", "Walnuss"}, {"Udo", "Haselnuss"},
	{"Vera", "Kastanie"}, {"Willi", "Linde"}, {"Xenia", "Ahorn"}, {"Yusuf", "Eiche"},
}

// pseudonym is the fixed pseudonym of member i: 43 characters of
// base64url, as the core derives them.
func pseudonym(i int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("vos-testcore member %d", i)))
	return base64.RawURLEncoding.EncodeToString(sum[:32])
}

// register is the register sorted by pseudonym (only the first member,
// Ida, has an account), and memberships the
// memberships sorted by member, department, start: the first twelve pay
// "Erwachsene" since 2015, the last four "Jugend"; the fifth to eighth
// play tennis since 2018 (a fee type without a rate in the flows).
func register() ([]RegisterMember, []Membership) {
	var members []RegisterMember
	var ms []Membership
	ft := func(id string) *string { return &id }
	for i, n := range memberNames {
		number := fmt.Sprintf("%d", 1001+i)
		p := pseudonym(i)
		m := RegisterMember{Member: p, GivenName: n[0], FamilyName: n[1], JoinedOn: "2015-01-01", MemberNumber: &number}
		if i == 0 {
			m.Sub = &ida.Sub
		}
		members = append(members, m)
		fee := "ft-erw"
		if i >= 12 {
			fee = "ft-jug"
		}
		ms = append(ms, Membership{Member: p, DepartmentID: "dep-haupt", FeeTypeID: ft(fee), StartedOn: "2015-01-01"})
		if i >= 4 && i < 8 {
			ms = append(ms, Membership{Member: p, DepartmentID: "dep-tennis", FeeTypeID: ft("ft-tennis"), StartedOn: "2018-01-01"})
		}
	}
	slices.SortFunc(members, func(a, b RegisterMember) int { return strings.Compare(a.Member, b.Member) })
	slices.SortFunc(ms, func(a, b Membership) int {
		return cmp.Or(strings.Compare(a.Member, b.Member), strings.Compare(a.DepartmentID, b.DepartmentID), strings.Compare(a.StartedOn, b.StartedOn))
	})
	return members, ms
}

// backChannel serves one of the lists behind the client secret of the
// module, one page (all entries fit). A wrong secret marks the members as
// refused, as the member directory does, so --break-secret shows.
func (tc *TestCore) backChannel(v func() any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !tc.clientOK(r) {
			tc.members.Store(membersRefused)
			tc.log.Warn("vos-testcore: back channel: wrong client credentials", "path", r.URL.Path)
			w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
			return
		}
		tc.members.Store(membersOK)
		writeTagged(w, r, v())
	}
}

func departmentsAnswer() any {
	return struct {
		Departments []Department `json:"departments"`
		FeeTypes    []FeeType    `json:"fee_types"`
	}{departments, feeTypes}
}

// ClubName is the name of the club the test core gives modules
// (vos-club.v1), so the browser check sees it on the printouts.
const ClubName = "Musterverein Testhausen e. V."

func clubAnswer() any {
	return struct {
		Name string `json:"name"`
	}{ClubName}
}

func registerAnswer() any {
	members, _ := register()
	return struct {
		Members []RegisterMember `json:"members"`
		Next    *string          `json:"next"`
	}{members, nil}
}

func membershipsAnswer() any {
	_, ms := register()
	return struct {
		Memberships []Membership `json:"memberships"`
		Next        *string      `json:"next"`
	}{ms, nil}
}
