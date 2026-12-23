package members

import "strings"

// countryNameList are the names of the countries of countryCodes in German
// and English as CLDR has them (the web UI shows the same through
// Intl.DisplayNames), one country per line: code, then its names.
const countryNameList = `
AD|Andorra
AE|Vereinigte Arabische Emirate|United Arab Emirates
AF|Afghanistan
AG|Antigua und Barbuda|Antigua & Barbuda
AI|Anguilla
AL|Albanien|Albania
AM|Armenien|Armenia
AO|Angola
AQ|Antarktis|Antarctica
AR|Argentinien|Argentina
AS|Amerikanisch-Samoa|American Samoa
AT|Österreich|Austria
AU|Australien|Australia
AW|Aruba
AX|Ålandinseln|Åland Islands
AZ|Aserbaidschan|Azerbaijan
BA|Bosnien und Herzegowina|Bosnia & Herzegovina
BB|Barbados
BD|Bangladesch|Bangladesh
BE|Belgien|Belgium
BF|Burkina Faso
BG|Bulgarien|Bulgaria
BH|Bahrain
BI|Burundi
BJ|Benin
BL|St. Barthélemy
BM|Bermuda
BN|Brunei Darussalam|Brunei
BO|Bolivien|Bolivia
BQ|Karibische Niederlande|Caribbean Netherlands
BR|Brasilien|Brazil
BS|Bahamas
BT|Bhutan
BV|Bouvetinsel|Bouvet Island
BW|Botsuana|Botswana
BY|Belarus
BZ|Belize
CA|Kanada|Canada
CC|Kokosinseln|Cocos (Keeling) Islands
CD|Kongo-Kinshasa|Congo - Kinshasa
CF|Zentralafrikanische Republik|Central African Republic
CG|Kongo-Brazzaville|Congo - Brazzaville
CH|Schweiz|Switzerland
CI|Côte d’Ivoire
CK|Cookinseln|Cook Islands
CL|Chile
CM|Kamerun|Cameroon
CN|China
CO|Kolumbien|Colombia
CR|Costa Rica
CU|Kuba|Cuba
CV|Cabo Verde|Cape Verde
CW|Curaçao
CX|Weihnachtsinsel|Christmas Island
CY|Zypern|Cyprus
CZ|Tschechien|Czechia
DE|Deutschland|Germany
DJ|Dschibuti|Djibouti
DK|Dänemark|Denmark
DM|Dominica
DO|Dominikanische Republik|Dominican Republic
DZ|Algerien|Algeria
EC|Ecuador
EE|Estland|Estonia
EG|Ägypten|Egypt
EH|Westsahara|Western Sahara
ER|Eritrea
ES|Spanien|Spain
ET|Äthiopien|Ethiopia
FI|Finnland|Finland
FJ|Fidschi|Fiji
FK|Falklandinseln|Falkland Islands
FM|Mikronesien|Micronesia
FO|Färöer|Faroe Islands
FR|Frankreich|France
GA|Gabun|Gabon
GB|Vereinigtes Königreich|United Kingdom
GD|Grenada
GE|Georgien|Georgia
GF|Französisch-Guayana|French Guiana
GG|Guernsey
GH|Ghana
GI|Gibraltar
GL|Grönland|Greenland
GM|Gambia
GN|Guinea
GP|Guadeloupe
GQ|Äquatorialguinea|Equatorial Guinea
GR|Griechenland|Greece
GS|Südgeorgien und die Südlichen Sandwichinseln|South Georgia & South Sandwich Islands
GT|Guatemala
GU|Guam
GW|Guinea-Bissau
GY|Guyana
HK|Sonderverwaltungsregion Hongkong|Hong Kong SAR China
HM|Heard und McDonaldinseln|Heard & McDonald Islands
HN|Honduras
HR|Kroatien|Croatia
HT|Haiti
HU|Ungarn|Hungary
ID|Indonesien|Indonesia
IE|Irland|Ireland
IL|Israel
IM|Isle of Man
IN|Indien|India
IO|Britisches Territorium im Indischen Ozean|British Indian Ocean Territory
IQ|Irak|Iraq
IR|Iran
IS|Island|Iceland
IT|Italien|Italy
JE|Jersey
JM|Jamaika|Jamaica
JO|Jordanien|Jordan
JP|Japan
KE|Kenia|Kenya
KG|Kirgisistan|Kyrgyzstan
KH|Kambodscha|Cambodia
KI|Kiribati
KM|Komoren|Comoros
KN|St. Kitts und Nevis|St. Kitts & Nevis
KP|Nordkorea|North Korea
KR|Südkorea|South Korea
KW|Kuwait
KY|Kaimaninseln|Cayman Islands
KZ|Kasachstan|Kazakhstan
LA|Laos
LB|Libanon|Lebanon
LC|St. Lucia
LI|Liechtenstein
LK|Sri Lanka
LR|Liberia
LS|Lesotho
LT|Litauen|Lithuania
LU|Luxemburg|Luxembourg
LV|Lettland|Latvia
LY|Libyen|Libya
MA|Marokko|Morocco
MC|Monaco
MD|Republik Moldau|Moldova
ME|Montenegro
MF|St. Martin
MG|Madagaskar|Madagascar
MH|Marshallinseln|Marshall Islands
MK|Nordmazedonien|North Macedonia
ML|Mali
MM|Myanmar|Myanmar (Burma)
MN|Mongolei|Mongolia
MO|Sonderverwaltungsregion Macau|Macao SAR China
MP|Nördliche Marianen|Northern Mariana Islands
MQ|Martinique
MR|Mauretanien|Mauritania
MS|Montserrat
MT|Malta
MU|Mauritius
MV|Malediven|Maldives
MW|Malawi
MX|Mexiko|Mexico
MY|Malaysia
MZ|Mosambik|Mozambique
NA|Namibia
NC|Neukaledonien|New Caledonia
NE|Niger
NF|Norfolkinsel|Norfolk Island
NG|Nigeria
NI|Nicaragua
NL|Niederlande|Netherlands
NO|Norwegen|Norway
NP|Nepal
NR|Nauru
NU|Niue
NZ|Neuseeland|New Zealand
OM|Oman
PA|Panama
PE|Peru
PF|Französisch-Polynesien|French Polynesia
PG|Papua-Neuguinea|Papua New Guinea
PH|Philippinen|Philippines
PK|Pakistan
PL|Polen|Poland
PM|St. Pierre und Miquelon|St. Pierre & Miquelon
PN|Pitcairninseln|Pitcairn Islands
PR|Puerto Rico
PS|Palästinensische Autonomiegebiete|Palestinian Territories
PT|Portugal
PW|Palau
PY|Paraguay
QA|Katar|Qatar
RE|Réunion
RO|Rumänien|Romania
RS|Serbien|Serbia
RU|Russland|Russia
RW|Ruanda|Rwanda
SA|Saudi-Arabien|Saudi Arabia
SB|Salomonen|Solomon Islands
SC|Seychellen|Seychelles
SD|Sudan
SE|Schweden|Sweden
SG|Singapur|Singapore
SH|St. Helena
SI|Slowenien|Slovenia
SJ|Spitzbergen und Jan Mayen|Svalbard & Jan Mayen
SK|Slowakei|Slovakia
SL|Sierra Leone
SM|San Marino
SN|Senegal
SO|Somalia
SR|Suriname
SS|Südsudan|South Sudan
ST|São Tomé und Príncipe|São Tomé & Príncipe
SV|El Salvador
SX|Sint Maarten
SY|Syrien|Syria
SZ|Eswatini
TC|Turks- und Caicosinseln|Turks & Caicos Islands
TD|Tschad|Chad
TF|Französische Süd- und Antarktisgebiete|French Southern Territories
TG|Togo
TH|Thailand
TJ|Tadschikistan|Tajikistan
TK|Tokelau
TL|Timor-Leste
TM|Turkmenistan
TN|Tunesien|Tunisia
TO|Tonga
TR|Türkei|Türkiye
TT|Trinidad und Tobago|Trinidad & Tobago
TV|Tuvalu
TW|Taiwan
TZ|Tansania|Tanzania
UA|Ukraine
UG|Uganda
UM|Amerikanische Überseeinseln|U.S. Outlying Islands
US|Vereinigte Staaten|United States
UY|Uruguay
UZ|Usbekistan|Uzbekistan
VA|Vatikanstadt|Vatican City
VC|St. Vincent und die Grenadinen|St. Vincent & Grenadines
VE|Venezuela
VG|Britische Jungferninseln|British Virgin Islands
VI|Amerikanische Jungferninseln|U.S. Virgin Islands
VN|Vietnam
VU|Vanuatu
WF|Wallis und Futuna|Wallis & Futuna
WS|Samoa
YE|Jemen|Yemen
YT|Mayotte
ZA|Südafrika|South Africa
ZM|Sambia|Zambia
ZW|Simbabwe|Zimbabwe
`

// countryAliases are other common spellings in member lists.
const countryAliases = `
DE|BRD|Bundesrepublik Deutschland|Federal Republic of Germany|D
AT|Oesterreich|Republik Österreich|A
CH|Schweizerische Eidgenossenschaft|Suisse|Svizzera
NL|Holland|The Netherlands
CZ|Tschechische Republik|Czech Republic
GB|Großbritannien|Grossbritannien|England|Great Britain|UK
US|USA|Vereinigte Staaten von Amerika|United States of America
TR|Turkey
MK|Mazedonien|Macedonia
HK|Hongkong|Hong Kong
CI|Elfenbeinküste|Ivory Coast
`

// countryByName maps the folded names (foldName) to the codes.
var countryByName = func() map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(countryNameList+countryAliases, "\n") {
		names := strings.Split(line, "|")
		for _, n := range names[1:] {
			m[foldName(n)] = names[0]
		}
	}
	return m
}()

// CountryCode returns the ISO 3166-1 alpha-2 code v names: the code itself
// or a German or English name of the country, without regard to case.
func CountryCode(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if code := strings.ToUpper(v); validCountry(code) {
		return code, true
	}
	code, ok := countryByName[foldName(v)]
	return code, ok
}
