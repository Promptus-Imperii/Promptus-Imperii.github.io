package main

import "net/http"

// handleEmailReveal shows the contact address once the captcha is solved, so scrapers can't read it.
func (a *app) handleEmailReveal(w http.ResponseWriter, r *http.Request) {
	// Claimed like for signups, so one solved captcha can't be reused here or for a signup.
	captcha, ok := verifyAltcha(a.cfg.AltchaKey, r.PostForm.Get("altcha"))
	if !ok || !a.captchas.claim(captcha, a.now()) {
		writeCaptchaError(w)
		return
	}
	writeHTML(w, http.StatusOK, render("email.html", a.cfg.ContactEmail))
}
