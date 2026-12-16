package records

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/vocabulary"
)

// keptWords are texts of the register that keep a forbidden word on
// purpose, keyed "<record>.<field>" as in the JSON of vos-records.
var keptWords = map[string]vocabulary.Exceptions{
	"de": {
		"records.inbox_deliveries.recipients":    "echter Vorstand mit dem Recht für das Postfach",
		"records.inbox_consents.data_categories": "echter Vorstand erfasst die Einwilligung",
		"records.inbox_consents.recipients":      "echter Vorstand mit dem Recht für das Postfach",
		"records.controller.data_subjects":       "Vorstandsmitglieder nach § 26 BGB",
	},
	"en": {
		"records.inbox_deliveries.recipients":    "the real board with the right for the inbox",
		"records.inbox_consents.data_categories": "the real board records the consent",
		"records.inbox_consents.recipients":      "the real board with the right for the inbox",
		"records.controller.data_subjects":       "board members under § 26 BGB",
	},
}

// texts returns every Text below v, De and En apart, keyed by the path of
// JSON names; a record is named by its ID.
func texts(key string, v reflect.Value, de, en *[]vocabulary.Text) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			texts(key, v.Elem(), de, en)
		}
	case reflect.Slice:
		for i := range v.Len() {
			name := strconv.Itoa(i)
			if r, ok := v.Index(i).Interface().(Record); ok {
				name = r.ID
			}
			texts(key+"."+name, v.Index(i), de, en)
		}
	case reflect.Struct:
		if t, ok := v.Interface().(Text); ok {
			key = strings.TrimPrefix(key, ".")
			*de = append(*de, vocabulary.Text{Key: key, Text: t.De})
			*en = append(*en, vocabulary.Text{Key: key, Text: t.En})
			return
		}
		for i := range v.NumField() {
			f := v.Type().Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if f.IsExported() && name != "" {
				texts(key+"."+name, v.Field(i), de, en)
			}
		}
	}
}

func TestVocabularyOfTheRegister(t *testing.T) {
	var de, en []vocabulary.Text
	texts("", reflect.ValueOf(Core), &de, &en)
	texts("", reflect.ValueOf(memberFieldRecords), &de, &en)
	if len(de) < 200 {
		t.Fatalf("only %d texts", len(de))
	}
	for lang, list := range map[string][]vocabulary.Text{"de": de, "en": en} {
		for _, p := range vocabulary.Problems(lang, list, keptWords[lang]) {
			t.Error(lang + ": " + p)
		}
	}
}

func TestTextsOfTheRegister(t *testing.T) {
	doc := &Doc{
		TOMs:    []Text{{De: "a", En: "b"}},
		Records: []Record{{ID: "r", Purpose: Text{De: "c", En: "d"}, ThirdCountryTransfers: []Transfer{{Details: Text{De: "e", En: "f"}}}}},
	}
	var de, en []vocabulary.Text
	texts("", reflect.ValueOf(doc), &de, &en)
	var keys []string
	for _, tx := range de {
		keys = append(keys, tx.Key+"="+tx.Text)
	}
	if !slices.Contains(keys, "toms.0=a") || !slices.Contains(keys, "records.r.purpose=c") || !slices.Contains(keys, "records.r.third_country_transfers.0.details=e") {
		t.Errorf("got %v", keys)
	}
	if len(en) != len(de) {
		t.Errorf("de %d, en %d", len(de), len(en))
	}
}
