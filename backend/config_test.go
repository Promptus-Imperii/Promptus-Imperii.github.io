package main

import "testing"

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

const testHMACKey = "0123456789abcdef0123456789abcdef"

// prodEnv is a valid production configuration with the given changes; "" removes a variable.
func prodEnv(changes map[string]string) map[string]string {
	m := map[string]string{
		"SMTP_HOST":                    "example-org.mail.protection.outlook.com",
		"SERVER_EMAIL_ADDRESS":         "noreply@example.org",
		"CORRESPONDANCE_EMAIL_ADDRESS": "info@example.org",
		"ALTCHA_HMAC_KEY":              testHMACKey,
	}
	for k, v := range changes {
		if v == "" {
			delete(m, k)
		} else {
			m[k] = v
		}
	}
	return m
}

func TestLoadConfigDefaults(t *testing.T) {
	c, err := loadConfig(env(prodEnv(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if c.SMTPHost != "example-org.mail.protection.outlook.com" || c.SMTPPort != 25 || c.SMTPFrom != "noreply@example.org" {
		t.Errorf("smtp = %s:%d from %s", c.SMTPHost, c.SMTPPort, c.SMTPFrom)
	}
	if c.Dev || c.DevProxy != "http://localhost:1313" {
		t.Errorf("dev = %v %s", c.Dev, c.DevProxy)
	}
	if string(c.AltchaKey) != testHMACKey {
		t.Errorf("altcha key = %q", c.AltchaKey)
	}
}

func TestLoadConfigErrors(t *testing.T) {
	cases := map[string]map[string]string{
		"no correspondence":        prodEnv(map[string]string{"CORRESPONDANCE_EMAIL_ADDRESS": ""}),
		"no sender":                {"CORRESPONDANCE_EMAIL_ADDRESS": "info@example.org"},
		"relay without host":       prodEnv(map[string]string{"SMTP_HOST": ""}),
		"no altcha key":            prodEnv(map[string]string{"ALTCHA_HMAC_KEY": ""}),
		"short altcha key":         prodEnv(map[string]string{"ALTCHA_HMAC_KEY": testHMACKey[:31]}),
		"bad port":                 {"DEV": "1", "CORRESPONDANCE_EMAIL_ADDRESS": "info@example.org", "SMTP_PORT": "abc"},
		"port zero":                prodEnv(map[string]string{"SMTP_PORT": "0"}),
		"port too high":            prodEnv(map[string]string{"SMTP_PORT": "65536"}),
		"negative port":            prodEnv(map[string]string{"SMTP_PORT": "-25"}),
		"dev with smtp host":       prodEnv(map[string]string{"DEV": "1"}),
		"correspondence no @":      prodEnv(map[string]string{"CORRESPONDANCE_EMAIL_ADDRESS": "info"}),
		"correspondence with name": prodEnv(map[string]string{"CORRESPONDANCE_EMAIL_ADDRESS": "Info <info@example.org>"}),
		"sender with name":         prodEnv(map[string]string{"SERVER_EMAIL_ADDRESS": "Server <noreply@example.org>"}),
		"sender list":              prodEnv(map[string]string{"SERVER_EMAIL_ADDRESS": "a@example.org, b@example.org"}),
		"dev with bad sender":      {"DEV": "1", "SERVER_EMAIL_ADDRESS": "noreply"},
	}
	for name, m := range cases {
		if _, err := loadConfig(env(m)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestLoadConfigDevNeedsNoCredentials(t *testing.T) {
	c, err := loadConfig(env(map[string]string{
		"DEV": "1",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Dev || len(c.AltchaKey) != 32 || c.ContactEmail != "info@example.org" {
		t.Errorf("got %+v", c)
	}
}

func TestLoadConfigAcceptsPortRange(t *testing.T) {
	for _, port := range []string{"1", "587", "65535"} {
		if _, err := loadConfig(env(prodEnv(map[string]string{"SMTP_PORT": port}))); err != nil {
			t.Errorf("port %s: %v", port, err)
		}
	}
}
