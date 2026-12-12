package main

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Signup holds the cleaned signup values by CSV column.
type Signup map[string]string

// signupRules lists the form fields in validation order; column is the CSV column a field fills.
// The country and the emergency contact's name fill their columns in parseSignup.
func signupRules(now time.Time) []rule {
	return []rule{
		{name: "legal_first_names", label: "Voornamen", column: "Voornamen"},
		{name: "nickname", label: "Roepnaam", column: "Roepnaam", optional: true},
		{name: "infix", label: "Tussenvoegsel", column: "Tussenvoegsel", optional: true},
		{name: "surname", label: "Achternaam", column: "Achternaam"},
		{name: "date_of_birth", label: "Geboortedatum", column: "Geboortedatum", check: checkBirthDate(now)},
		{name: "address", label: "Adres", column: "Adres"},
		{name: "country", label: "Land", check: checkOneOf("Land", "NL", "BE")},
		{name: "postal_code", label: "Postcode", column: "Postcode", normalize: upperNoSpaces, check: checkPostalCode},
		{name: "city", label: "Woonplaats", column: "Woonplaats"},
		{name: "email", label: "E-mailadres", column: "E-mail", check: checkEmail},
		{name: "phone", label: "Telefoonnummer", column: "Telefoonnummer", skipFormulaCheck: true, normalize: stripPhoneSeparators, check: checkPhone("Telefoonnummer")},
		{name: "cohort_year", label: "Cohortjaar", column: "Cohortjaar", check: checkCohortYear},
		{name: "emergency_contact_first_name", label: "Voornaam noodcontact"},
		{name: "emergency_contact_infix", label: "Tussenvoegsel noodcontact", optional: true},
		{name: "emergency_contact_surname", label: "Achternaam noodcontact"},
		{name: "emergency_contact_phone_number", label: "Telefoonnummer noodcontact", column: "Noodnummer (Telefoonnummer)", skipFormulaCheck: true, normalize: stripPhoneSeparators, check: checkPhone("Telefoonnummer noodcontact")},
		{name: "iban", label: "IBAN", column: "IBAN", normalize: upperNoSpaces, check: checkIBAN},
		{name: "account_holder", label: "Naam rekeninghouder", column: "Naam rekeninghouder"},
	}
}

var countryNames = map[string]string{"NL": "Nederland", "BE": "België"}

func parseSignup(form url.Values, now time.Time) (Signup, []string) {
	rules := signupRules(now)
	values, errs := validate(form, rules)
	if form.Get("accept_contribution") == "" {
		errs = append(errs, "Je moet akkoord gaan met de contributie")
	}
	if form.Get("accept_terms_and_conditions") == "" {
		errs = append(errs, "Je moet akkoord gaan met de algemene voorwaarden")
	}
	// Every member studies ICT and signs up as a member.
	s := Signup{
		"Land":      countryNames[values["country"]],
		"Opleiding": "ICT",
		"Type":      "Lid",
		"Noodnummer (Naam)": joinName(values["emergency_contact_first_name"],
			values["emergency_contact_infix"], values["emergency_contact_surname"]),
	}
	for _, r := range rules {
		if r.column != "" {
			s[r.column] = values[r.name]
		}
	}
	return s, errs
}

// csvHeader is the column order of the secretary's import; don't change it.
var csvHeader = []string{
	"Voornamen", "Roepnaam", "Tussenvoegsel", "Achternaam", "Geboortedatum", "Adres", "Postcode",
	"Woonplaats", "Land", "E-mail", "Opleiding", "Type", "Telefoonnummer", "Cohortjaar",
	"Noodnummer (Naam)", "Noodnummer (Telefoonnummer)", "IBAN", "Naam rekeninghouder",
}

// csv builds the secretary's CSV. The BOM makes Excel read UTF-8.
func (s Signup) csv() ([]byte, error) {
	row := make([]string, len(csvHeader))
	for i, column := range csvHeader {
		row[i] = s[column]
	}
	var b bytes.Buffer
	b.WriteString("\uFEFF")
	w := csv.NewWriter(&b)
	_ = w.Write(csvHeader)
	_ = w.Write(row)
	w.Flush() // the writer keeps the first error for w.Error
	return b.Bytes(), w.Error()
}

func (s Signup) fullName() string {
	return joinName(cmp.Or(s["Roepnaam"], s["Voornamen"]), s["Tussenvoegsel"], s["Achternaam"])
}

func joinName(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), " ")
}

const msgTooMany = "Er komen nu te veel aanmeldingen binnen. Probeer het over een paar minuten opnieuw."

func (a *app) handleSignup(w http.ResponseWriter, r *http.Request) {
	captcha, ok := verifyAltcha(a.cfg.AltchaKey, r.PostForm.Get("altcha"))
	if !ok {
		writeCaptchaError(w)
		return
	}
	member, errs := parseSignup(r.PostForm, a.now())
	if len(errs) > 0 {
		log.Printf("signup rejected: %d validation errors", len(errs)) //nolint:gosec // only logs a count
		writeErrors(w, http.StatusUnprocessableEntity, errs)
		return
	}
	// One signup per solved captcha, so a captcha can't be replayed to send many signups.
	if !a.captchas.claim(captcha, a.now()) {
		log.Println("signup rejected: captcha already used")
		writeCaptchaError(w)
		return
	}
	// Checked after validation, so typos don't count. A limited request gives the captcha back.
	if !a.limiter.allow(a.now()) {
		log.Println("signup rejected: rate limited")
		a.captchas.release(captcha)
		writeErrors(w, http.StatusTooManyRequests, []string{msgTooMany})
		return
	}

	failedMsg := []string{"Er is iets fout gegaan tijdens het verwerken van je aanmelding. Meld jezelf aan via " + a.cfg.ContactEmail}
	data, err := member.csv()
	if err != nil {
		log.Printf("signup csv: %v", err)
		a.captchas.release(captcha)
		writeErrors(w, http.StatusInternalServerError, failedMsg)
		return
	}
	err = a.mailer.Send(r.Context(), Mail{
		To:         a.cfg.ContactEmail,
		Subject:    "[Server] Nieuwe aanmelding lid: " + truncate(member.fullName(), maxSubjectName),
		Body:       "Nieuw lid aangemeld, zie bijlage.",
		Attachment: &Attachment{Name: "nieuw_lid.csv", ContentType: "text/csv; charset=utf-8", Data: data},
	})
	if err != nil {
		log.Printf("signup mail to secretary: %v", err)
		a.captchas.release(captcha)
		writeErrors(w, http.StatusInternalServerError, failedMsg)
		return
	}
	log.Println("signup processed")
	redirect(w, "/signup_success/")
}

// maxSubjectName keeps the subject under the 998-character line limit.
const maxSubjectName = 60

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}
