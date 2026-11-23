package sepa

import (
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Limits of a file.
const (
	// MaxTransactions is the most transactions (mandates) of one file and
	// so of one collection.
	MaxTransactions = 5000
	// MaxAmountCents is the most a transaction and the whole file may
	// carry: 999 999 999,99 €.
	MaxAmountCents = 99_999_999_999
)

// Namespace is that of pain.008.001.08.
const Namespace = "urn:iso:std:iso:20022:tech:xsd:pain.008.001.08"

// notProvided stands for the BIC, which is not needed within the EEA.
const notProvided = "NOTPROVIDED"

// ErrInvalid means the input cannot make a valid file; it never holds
// the input.
var ErrInvalid = errors.New("sepa: invalid input")

func invalid(field string) error { return fmt.Errorf("%w: %s", ErrInvalid, field) }

// Creditor is the club as it appears in the file.
type Creditor struct {
	Name       string
	CreditorID string
	IBAN       string
}

// Transaction is the direct debit of one mandate.
type Transaction struct {
	EndToEndID  string
	AmountCents int64
	// MandateID is the mandate reference, SignedOn the day it was
	// signed (YYYY-MM-DD).
	MandateID string
	SignedOn  string
	// DebtorName is the account holder, DebtorIBAN their account.
	DebtorName string
	DebtorIBAN string
	// Purpose is the remittance text (see Purpose).
	Purpose string
	// AmendSMNDA reports a new account of the debtor; OldCreditorID a
	// creditor ID changed since the last collection.
	AmendSMNDA    bool
	OldCreditorID string
}

// File is one collection: one payment information block, CORE, always
// RCUR.
type File struct {
	MsgID string
	// CreatedAt is CreDtTm, an ISO date and time.
	CreatedAt      string
	CollectionDate string
	Creditor       Creditor
	Transactions   []Transaction
}

// Purpose is the remittance text of a transaction: "Mitgliedsbeitrag",
// the years of the periods collected and the mandate reference, without
// names, so that the file does not depend on the register.
func Purpose(years []string, reference string) string {
	ys := slices.Clone(years)
	slices.Sort(ys)
	ys = slices.Compact(ys)
	return Text("Mitgliedsbeitrag "+strings.Join(ys, "/")+" "+reference, MaxPurposeLen)
}

var (
	ibanPattern = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{1,30}$`)
	idPattern   = regexp.MustCompile(`^[A-Za-z0-9+?/:().,' -]{1,35}$`)
	credPattern = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{1,31}$`)
)

func validDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// Amount formats cents as euros with two decimals.
func Amount(cents int64) string { return fmt.Sprintf("%d.%02d", cents/100, cents%100) }

// Build writes the file as XML. It checks every field and computes
// NbOfTxs and CtrlSum itself; names and purposes are put in the
// character set of SEPA and cut to their length. The same input gives
// the same bytes.
func Build(f File) ([]byte, error) {
	n := len(f.Transactions)
	switch {
	case n == 0 || n > MaxTransactions:
		return nil, invalid("transactions")
	case !idPattern.MatchString(f.MsgID):
		return nil, invalid("msg_id")
	case !validDate(f.CollectionDate):
		return nil, invalid("collection_date")
	case f.CreatedAt == "":
		return nil, invalid("created_at")
	case !credPattern.MatchString(f.Creditor.CreditorID):
		return nil, invalid("creditor_id")
	case !ibanPattern.MatchString(f.Creditor.IBAN):
		return nil, invalid("creditor_iban")
	}
	if _, err := time.Parse(time.RFC3339Nano, f.CreatedAt); err != nil {
		return nil, invalid("created_at")
	}
	creditorName := Text(f.Creditor.Name, MaxNameLen)
	if creditorName == "" {
		return nil, invalid("creditor_name")
	}
	var total int64
	txs := make([]txInf, 0, n)
	for _, t := range f.Transactions {
		if t.AmountCents < 1 || t.AmountCents > MaxAmountCents || total > MaxAmountCents-t.AmountCents {
			return nil, invalid("amount")
		}
		total += t.AmountCents
		tx, err := transaction(t, f.Creditor.CreditorID)
		if err != nil {
			return nil, err
		}
		txs = append(txs, tx)
	}
	nb, sum := fmt.Sprint(n), Amount(total)
	doc := document{
		XMLNS: Namespace,
		Initn: initiation{
			GrpHdr: groupHeader{MsgID: f.MsgID, CreDtTm: f.CreatedAt, NbOfTxs: nb, CtrlSum: sum, InitgPty: party{Nm: creditorName}},
			PmtInf: paymentInf{
				PmtInfID: f.MsgID, PmtMtd: "DD", NbOfTxs: nb, CtrlSum: sum,
				PmtTpInf:     paymentType{SvcLvl: code{Cd: "SEPA"}, LclInstrm: code{Cd: "CORE"}, SeqTp: "RCUR"},
				ReqdColltnDt: f.CollectionDate,
				Cdtr:         party{Nm: creditorName},
				CdtrAcct:     account{ID: accountID{IBAN: f.Creditor.IBAN}},
				CdtrAgt:      agentNotProvided(),
				ChrgBr:       "SLEV",
				CdtrSchmeID:  schemeID(f.Creditor.CreditorID),
				DrctDbtTxInf: txs,
			},
		},
	}
	out, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("sepa: marshal: %w", err)
	}
	return append(append([]byte(xml.Header), out...), '\n'), nil
}

func transaction(t Transaction, creditorID string) (txInf, error) {
	name := Text(t.DebtorName, MaxNameLen)
	switch {
	case !idPattern.MatchString(t.EndToEndID):
		return txInf{}, invalid("end_to_end_id")
	case !idPattern.MatchString(t.MandateID):
		return txInf{}, invalid("mandate_id")
	case !validDate(t.SignedOn):
		return txInf{}, invalid("signed_on")
	case !ibanPattern.MatchString(t.DebtorIBAN):
		return txInf{}, invalid("debtor_iban")
	case name == "":
		return txInf{}, invalid("debtor_name")
	case t.OldCreditorID != "" && !credPattern.MatchString(t.OldCreditorID):
		return txInf{}, invalid("old_creditor_id")
	}
	mandate := mandateInf{MndtID: t.MandateID, DtOfSgntr: t.SignedOn}
	// A creditor ID changed and changed back (A→B→A) is no change.
	oldCreditor := t.OldCreditorID != "" && t.OldCreditorID != creditorID
	if t.AmendSMNDA || oldCreditor {
		mandate.AmdmntInd = "true"
		mandate.AmdmntInfDtls = &amendment{}
		if oldCreditor {
			id := schemeID(t.OldCreditorID)
			mandate.AmdmntInfDtls.OrgnlCdtrSchmeID = &id
		}
		if t.AmendSMNDA {
			mandate.AmdmntInfDtls.OrgnlDbtrAcct = &account{ID: accountID{Othr: &other{ID: "SMNDA"}}}
		}
	} else {
		mandate.AmdmntInd = "false"
	}
	return txInf{
		PmtID:     paymentID{EndToEndID: t.EndToEndID},
		InstdAmt:  amount{Ccy: "EUR", Value: Amount(t.AmountCents)},
		DrctDbtTx: directDebit{MndtRltdInf: mandate},
		DbtrAgt:   agentNotProvided(),
		Dbtr:      party{Nm: name},
		DbtrAcct:  account{ID: accountID{IBAN: t.DebtorIBAN}},
		RmtInf:    remittance{Ustrd: Text(t.Purpose, MaxPurposeLen)},
	}, nil
}

func agentNotProvided() agent {
	return agent{FinInstnID: finInstn{Othr: &other{ID: notProvided}}}
}

func schemeID(id string) creditorScheme {
	return creditorScheme{ID: schemeParty{PrvtID: privateID{Othr: schemeOther{ID: id, SchmeNm: schemeName{Prtry: "SEPA"}}}}}
}

// The elements of pain.008.001.08 the file uses, in the order of the
// schema.
type (
	document struct {
		XMLName xml.Name   `xml:"Document"`
		XMLNS   string     `xml:"xmlns,attr"`
		Initn   initiation `xml:"CstmrDrctDbtInitn"`
	}
	initiation struct {
		GrpHdr groupHeader `xml:"GrpHdr"`
		PmtInf paymentInf  `xml:"PmtInf"`
	}
	groupHeader struct {
		MsgID    string `xml:"MsgId"`
		CreDtTm  string `xml:"CreDtTm"`
		NbOfTxs  string `xml:"NbOfTxs"`
		CtrlSum  string `xml:"CtrlSum"`
		InitgPty party  `xml:"InitgPty"`
	}
	party struct {
		Nm string `xml:"Nm"`
	}
	paymentInf struct {
		PmtInfID     string         `xml:"PmtInfId"`
		PmtMtd       string         `xml:"PmtMtd"`
		NbOfTxs      string         `xml:"NbOfTxs"`
		CtrlSum      string         `xml:"CtrlSum"`
		PmtTpInf     paymentType    `xml:"PmtTpInf"`
		ReqdColltnDt string         `xml:"ReqdColltnDt"`
		Cdtr         party          `xml:"Cdtr"`
		CdtrAcct     account        `xml:"CdtrAcct"`
		CdtrAgt      agent          `xml:"CdtrAgt"`
		ChrgBr       string         `xml:"ChrgBr"`
		CdtrSchmeID  creditorScheme `xml:"CdtrSchmeId"`
		DrctDbtTxInf []txInf        `xml:"DrctDbtTxInf"`
	}
	paymentType struct {
		SvcLvl    code   `xml:"SvcLvl"`
		LclInstrm code   `xml:"LclInstrm"`
		SeqTp     string `xml:"SeqTp"`
	}
	code struct {
		Cd string `xml:"Cd"`
	}
	account struct {
		ID accountID `xml:"Id"`
	}
	accountID struct {
		IBAN string `xml:"IBAN,omitempty"`
		Othr *other `xml:"Othr,omitempty"`
	}
	other struct {
		ID string `xml:"Id"`
	}
	agent struct {
		FinInstnID finInstn `xml:"FinInstnId"`
	}
	finInstn struct {
		Othr *other `xml:"Othr"`
	}
	creditorScheme struct {
		ID schemeParty `xml:"Id"`
	}
	schemeParty struct {
		PrvtID privateID `xml:"PrvtId"`
	}
	privateID struct {
		Othr schemeOther `xml:"Othr"`
	}
	schemeOther struct {
		ID      string     `xml:"Id"`
		SchmeNm schemeName `xml:"SchmeNm"`
	}
	schemeName struct {
		Prtry string `xml:"Prtry"`
	}
	txInf struct {
		PmtID     paymentID   `xml:"PmtId"`
		InstdAmt  amount      `xml:"InstdAmt"`
		DrctDbtTx directDebit `xml:"DrctDbtTx"`
		DbtrAgt   agent       `xml:"DbtrAgt"`
		Dbtr      party       `xml:"Dbtr"`
		DbtrAcct  account     `xml:"DbtrAcct"`
		RmtInf    remittance  `xml:"RmtInf"`
	}
	paymentID struct {
		EndToEndID string `xml:"EndToEndId"`
	}
	amount struct {
		Ccy   string `xml:"Ccy,attr"`
		Value string `xml:",chardata"`
	}
	directDebit struct {
		MndtRltdInf mandateInf `xml:"MndtRltdInf"`
	}
	mandateInf struct {
		MndtID        string     `xml:"MndtId"`
		DtOfSgntr     string     `xml:"DtOfSgntr"`
		AmdmntInd     string     `xml:"AmdmntInd"`
		AmdmntInfDtls *amendment `xml:"AmdmntInfDtls,omitempty"`
	}
	amendment struct {
		OrgnlCdtrSchmeID *creditorScheme `xml:"OrgnlCdtrSchmeId,omitempty"`
		OrgnlDbtrAcct    *account        `xml:"OrgnlDbtrAcct,omitempty"`
	}
	remittance struct {
		Ustrd string `xml:"Ustrd"`
	}
)
