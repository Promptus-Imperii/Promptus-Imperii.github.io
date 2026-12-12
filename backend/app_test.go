package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	altcha "github.com/altcha-org/altcha-lib-go/v2"
)

type fakeMailer struct {
	sent []Mail
	fail map[string]bool // recipient -> fail
}

func (f *fakeMailer) Send(_ context.Context, m Mail) error {
	if f.fail[m.To] {
		return fmt.Errorf("smtp down, affected recipient(s): %s", m.To) // like go-mail
	}
	f.sent = append(f.sent, m)
	return nil
}

func testApp() (*app, *fakeMailer) {
	m := &fakeMailer{fail: map[string]bool{}}
	return &app{
		cfg:      Config{ContactEmail: "info@example.org", AltchaKey: testKey},
		mailer:   m,
		captchas: newUsedCaptchas(),
		limiter:  newLimiter(signupLimit),
		now:      func() time.Time { return testNow },
	}, m
}

// post sends a form and checks the status code. It returns the body and the HX-Redirect header.
func post(t *testing.T, a *app, path string, form url.Values, wantCode int) (body, redirect string) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), "POST", path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, req)
	if rec.Code != wantCode {
		t.Fatalf("%s: code %d, want %d, body %s", path, rec.Code, wantCode, rec.Body)
	}
	if rec.Body.Len() > 0 && rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Errorf("%s: content-type %q", path, rec.Header().Get("Content-Type"))
	}
	return rec.Body.String(), rec.Header().Get("HX-Redirect")
}

func withCaptcha(t *testing.T, f url.Values) url.Values {
	f.Set("altcha", solve(t, challenge(t)))
	return f
}

func TestChallengeEndpoint(t *testing.T) {
	a, _ := testApp()
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/api/captcha-challenge", nil))
	var c altcha.Challenge
	if err := json.NewDecoder(rec.Body).Decode(&c); err != nil || c.Signature == "" {
		t.Fatalf("challenge %+v, %v", c, err)
	}
}

func TestSignupSuccess(t *testing.T) {
	a, m := testApp()
	_, redirect := post(t, a, "/api/signup", withCaptcha(t, validForm()), 204)
	if redirect != "/signup_success/" {
		t.Errorf("redirect = %q", redirect)
	}
	// Only the secretary gets a mail, never an address the visitor typed.
	if len(m.sent) != 1 {
		t.Fatalf("sent %d mails", len(m.sent))
	}
	secretary := m.sent[0]
	if secretary.To != "info@example.org" || secretary.Subject != "[Server] Nieuwe aanmelding lid: Zoë van Müller" || secretary.Attachment == nil {
		t.Errorf("secretary mail = %+v", secretary)
	}
}

func TestSignupValidationErrors(t *testing.T) {
	a, m := testApp()
	f := validForm()
	f.Set("iban", "NL00")
	body, _ := post(t, a, "/api/signup", withCaptcha(t, f), 422)
	if !strings.Contains(body, `<div id="errors"`) || !strings.Contains(body, "IBAN is ongeldig") {
		t.Errorf("body = %s", body)
	}
	if len(m.sent) != 0 {
		t.Error("mail sent despite errors")
	}
}

func TestSignupRetryWithSameCaptcha(t *testing.T) {
	a, m := testApp()
	f := withCaptcha(t, validForm())
	f.Set("iban", "NL00")
	post(t, a, "/api/signup", f, 422)
	f.Set("iban", "NL91ABNA0417164300")
	_, redirect := post(t, a, "/api/signup", f, 204)
	if redirect == "" || len(m.sent) != 1 {
		t.Errorf("retry failed: redirect %q, sent %d", redirect, len(m.sent))
	}
}

func TestSignupInvalidCaptcha(t *testing.T) {
	a, m := testApp()
	f := validForm()
	f.Set("altcha", "bogus")
	body, _ := post(t, a, "/api/signup", f, 422)
	if !strings.Contains(body, "Klik opnieuw op de captcha") || strings.Contains(body, "formuliervelden") || len(m.sent) != 0 {
		t.Errorf("body = %s", body)
	}
}

func TestSignupSecretaryMailFailure(t *testing.T) {
	a, m := testApp()
	m.fail["info@example.org"] = true
	body, redirect := post(t, a, "/api/signup", withCaptcha(t, validForm()), 500)
	if !strings.Contains(body, "Er is iets fout gegaan") || !strings.Contains(body, "info@example.org") {
		t.Errorf("body = %s", body)
	}
	if redirect != "" || len(m.sent) != 0 {
		t.Error("must not succeed")
	}
}

func TestEmailReveal(t *testing.T) {
	a, _ := testApp()
	body, _ := post(t, a, "/api/email", withCaptcha(t, url.Values{}), 200)
	if !strings.Contains(body, `<div id="email-block"`) || !strings.Contains(body, `href="mailto:info@example.org"`) {
		t.Errorf("body = %s", body)
	}

	bad, _ := post(t, a, "/api/email", url.Values{"altcha": {"x"}}, 422)
	if strings.Contains(bad, "mailto:") || !strings.Contains(bad, "captcha") {
		t.Errorf("bad captcha body = %s", bad)
	}
}

func TestEmailRevealClaimsCaptcha(t *testing.T) {
	a, m := testApp()
	captcha := withCaptcha(t, url.Values{}).Get("altcha")
	post(t, a, "/api/email", url.Values{"altcha": {captcha}}, 200)
	if body, _ := post(t, a, "/api/email", url.Values{"altcha": {captcha}}, 422); strings.Contains(body, "mailto:") {
		t.Errorf("second reveal = %s", body)
	}
	f := validForm()
	f.Set("altcha", captcha)
	post(t, a, "/api/signup", f, 422)
	if len(m.sent) != 0 {
		t.Error("signup accepted a captcha already used for the email reveal")
	}
}

func TestRoutesOnlyUnderAPI(t *testing.T) {
	a, _ := testApp()
	if body, _ := post(t, a, "/api/email", withCaptcha(t, url.Values{}), 200); !strings.Contains(body, "mailto:") {
		t.Errorf("/api/email: %s", body)
	}
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{"POST", "/email", 404},
		{"POST", "/signup", 404},
		{"GET", "/captcha-challenge", 404},
		{"GET", "/api/signup", 405},
	} {
		rec := httptest.NewRecorder()
		a.routes().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), c.method, c.path, nil))
		if rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, rec.Code, c.want)
		}
	}
}

func TestSignupSubjectCutsOffLongNames(t *testing.T) {
	a, m := testApp()
	f := validForm()
	long := strings.Repeat("ë", 200)
	f.Set("nickname", long)
	f.Set("infix", long)
	f.Set("surname", long)
	post(t, a, "/api/signup", withCaptcha(t, f), 204)
	if len(m.sent) != 1 {
		t.Fatalf("sent %d mails", len(m.sent))
	}
	want := "[Server] Nieuwe aanmelding lid: " + strings.Repeat("ë", 60) + "…"
	if m.sent[0].Subject != want {
		t.Errorf("subject = %q", m.sent[0].Subject)
	}
	csv := string(m.sent[0].Attachment.Data)
	if !strings.Contains(csv, long+","+long+",") {
		t.Error("CSV must keep the full name")
	}
}

func TestSignupCaptchaOnlyOnce(t *testing.T) {
	a, m := testApp()
	f := withCaptcha(t, validForm())
	post(t, a, "/api/signup", f, 204)
	f.Set("email", "someone-else@example.org")
	if body, _ := post(t, a, "/api/signup", f, 422); !strings.Contains(body, "captcha") {
		t.Errorf("body = %s", body)
	}
	if len(m.sent) != 1 {
		t.Errorf("sent %d mails, want 1", len(m.sent))
	}
}

func TestSignupFailedMailReleasesCaptcha(t *testing.T) {
	a, m := testApp()
	m.fail["info@example.org"] = true
	f := withCaptcha(t, validForm())
	post(t, a, "/api/signup", f, 500)
	delete(m.fail, "info@example.org")
	post(t, a, "/api/signup", f, 204)
}

func TestSignupIgnoresQueryParameters(t *testing.T) {
	a, _ := testApp()
	f := withCaptcha(t, validForm())
	iban := f.Get("iban")
	f.Del("iban")
	if body, _ := post(t, a, "/api/signup?iban="+url.QueryEscape(iban), f, 422); !strings.Contains(body, "IBAN is verplicht") {
		t.Errorf("body = %s", body)
	}
}

func TestOversizedFormIsNotACaptchaError(t *testing.T) {
	a, _ := testApp()
	body, _ := post(t, a, "/api/signup", url.Values{"x": {strings.Repeat("a", 70<<10)}}, 413)
	if strings.Contains(body, "captcha") || !strings.Contains(body, "kon niet worden verwerkt") {
		t.Errorf("body = %s", body)
	}
}

func TestSignupRateLimitKeepsCaptchaAndIgnoresTypos(t *testing.T) {
	a, m := testApp()
	a.limiter = newLimiter(rateLimit{time.Minute, 1})
	invalid := withCaptcha(t, validForm())
	invalid.Set("iban", "NL00")
	post(t, a, "/api/signup", invalid, 422)
	post(t, a, "/api/signup", withCaptcha(t, validForm()), 204)

	f := withCaptcha(t, validForm())
	if body, _ := post(t, a, "/api/signup", f, 429); !strings.Contains(body, "te veel aanmeldingen") {
		t.Errorf("body = %s", body)
	}
	a.now = func() time.Time { return testNow.Add(time.Minute) }
	post(t, a, "/api/signup", f, 204) // the limited request didn't use up the captcha
	if len(m.sent) != 2 {
		t.Errorf("sent %d mails, want 2", len(m.sent))
	}
}

func TestLimiterRefills(t *testing.T) {
	l := newLimiter(rateLimit{time.Minute, 2})
	// A burst of 2, then one token back per minute.
	for i, want := range []bool{true, true, false} {
		if l.allow(testNow) != want {
			t.Fatalf("request %d: want allowed %v", i, want)
		}
	}
	for i, want := range []bool{true, false} {
		if l.allow(testNow.Add(time.Minute)) != want {
			t.Errorf("request %d a minute later: want allowed %v", i, want)
		}
	}
	// The bucket never holds more than the burst.
	later := testNow.Add(time.Hour)
	for i, want := range []bool{true, true, false} {
		if l.allow(later) != want {
			t.Errorf("request %d an hour later: want allowed %v", i, want)
		}
	}
}

// Only captcha errors make the frontend reset the widget; a typo keeps the solution usable.
func TestCaptchaInvalidHeader(t *testing.T) {
	a, _ := testApp()
	invalidIBAN := validForm()
	invalidIBAN.Set("iban", "NL00")
	bogus := validForm()
	bogus.Set("altcha", "bogus")
	for _, c := range []struct {
		path string
		form url.Values
		want string
	}{
		{"/api/signup", withCaptcha(t, invalidIBAN), ""},
		{"/api/signup", bogus, "1"},
		{"/api/email", url.Values{"altcha": {"bogus"}}, "1"},
	} {
		req := httptest.NewRequestWithContext(t.Context(), "POST", c.path, strings.NewReader(c.form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		a.routes().ServeHTTP(rec, req)
		if got := rec.Header().Get("Captcha-Invalid"); got != c.want {
			t.Errorf("%s %v: Captcha-Invalid %q, want %q", c.path, c.form.Get("iban"), got, c.want)
		}
	}
}
