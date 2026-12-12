package main

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
)

type Config struct {
	Dev          bool
	DevProxy     string
	SMTPHost     string
	SMTPPort     int
	SMTPFrom     string
	ContactEmail string
	AltchaKey    []byte
}

const minAltchaKeyLen = 32

func loadConfig(getenv func(string) string) (Config, error) {
	c := Config{
		Dev:          getenv("DEV") == "1",
		DevProxy:     cmp.Or(getenv("DEV_PROXY"), "http://localhost:1313"),
		SMTPHost:     getenv("SMTP_HOST"),
		SMTPFrom:     getenv("SERVER_EMAIL_ADDRESS"),
		ContactEmail: getenv("CORRESPONDANCE_EMAIL_ADDRESS"),
		AltchaKey:    []byte(getenv("ALTCHA_HMAC_KEY")),
	}

	port, err := strconv.Atoi(cmp.Or(getenv("SMTP_PORT"), "25"))
	if err != nil || port < 1 || port > 65535 {
		return c, errors.New("SMTP_PORT must be a port number from 1 to 65535")
	}
	c.SMTPPort = port

	// DEV=1 only logs mails, so in production every signup would be lost without an error.
	if c.Dev && c.SMTPHost != "" {
		return c, errors.New("DEV=1 and SMTP_HOST are both set; DEV=1 is only for development")
	}

	// In development nothing else needs to be set: `DEV=1 go run .` is enough.
	if c.Dev {
		c.ContactEmail = cmp.Or(c.ContactEmail, "info@example.org")
	}
	if c.ContactEmail == "" {
		return c, errors.New("CORRESPONDANCE_EMAIL_ADDRESS is not set")
	}
	if !c.Dev && (c.SMTPHost == "" || c.SMTPFrom == "") {
		return c, errors.New("SMTP_HOST and SERVER_EMAIL_ADDRESS must be set")
	}
	if err := checkAddress("CORRESPONDANCE_EMAIL_ADDRESS", c.ContactEmail); err != nil {
		return c, err
	}
	if c.SMTPFrom != "" {
		if err := checkAddress("SERVER_EMAIL_ADDRESS", c.SMTPFrom); err != nil {
			return c, err
		}
	}

	// A short key can be brute-forced offline from one challenge, after which anyone can forge captchas.
	if !c.Dev && len(c.AltchaKey) < minAltchaKeyLen {
		return c, fmt.Errorf("ALTCHA_HMAC_KEY must be at least %d bytes, for example from `openssl rand -hex 32`", minAltchaKeyLen)
	}
	// In development, a random key is fine: challenges stop working on restart.
	if len(c.AltchaKey) == 0 {
		c.AltchaKey = make([]byte, 32)
		rand.Read(c.AltchaKey)
	}
	return c, nil
}

// checkAddress wants a bare address such as info@example.org, without a display name.
func checkAddress(name, value string) error {
	if a, err := mail.ParseAddress(value); err != nil || a.Address != value {
		return fmt.Errorf("%s is not a valid email address: %q", name, value)
	}
	return nil
}
