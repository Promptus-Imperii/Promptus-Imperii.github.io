package main

import (
	"bytes"
	"context"
	"log"
	"time"

	gomail "github.com/wneessen/go-mail"
)

// Mail is the signup mail: a text body with the member's CSV attached.
type Mail struct {
	To, Subject, Body string
	CSV               []byte
}

const (
	csvName        = "nieuw_lid.csv"
	csvContentType = "text/csv; charset=utf-8"
)

// smtpTimeout limits one complete send. A signup waits for its mail before it answers, which
// must fit well within htmx's 60-second request timeout, or the visitor sees an error for a
// signup that went through and may submit it again.
const smtpTimeout = 30 * time.Second

type Mailer interface {
	Send(context.Context, Mail) error
}

// smtpMailer sends to a Microsoft 365 connector relay: STARTTLS, no login.
// The connector trusts the server's IP.
type smtpMailer struct {
	host string
	port int
	from string
}

func (m smtpMailer) Send(ctx context.Context, mail Mail) error {
	message, err := buildMessage(m.from, mail)
	if err != nil {
		return err
	}
	client, err := gomail.NewClient(m.host,
		gomail.WithPort(m.port),
		gomail.WithTLSPolicy(gomail.TLSMandatory),
		gomail.WithTimeout(smtpTimeout),
	)
	if err != nil {
		return err
	}
	// Finish the send even if the visitor leaves, but never take longer than smtpTimeout.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), smtpTimeout)
	defer cancel()
	return client.DialAndSendWithContext(ctx, message)
}

// logMailer is used with DEV=1. It logs mails instead of sending them, including the
// attachment (the signup CSV), so you can check what would be sent. Production never logs
// the attachment, because it holds the member's personal data.
type logMailer struct{}

func (logMailer) Send(_ context.Context, m Mail) error {
	log.Printf("DEV mail to %s: %q\n%s", m.To, m.Subject, m.Body)
	// The CSV starts with a BOM for Excel; it is invisible in a terminal.
	log.Printf("DEV attachment %s (%s):\n%s", csvName, csvContentType, bytes.TrimPrefix(m.CSV, []byte("\uFEFF")))
	return nil
}

func buildMessage(from string, mail Mail) (*gomail.Msg, error) {
	message := gomail.NewMsg()
	if err := message.From(from); err != nil {
		return nil, err
	}
	if err := message.To(mail.To); err != nil {
		return nil, err
	}
	message.Subject(mail.Subject)
	message.SetDate()
	message.SetBodyString(gomail.TypeTextPlain, mail.Body)
	err := message.AttachReader(csvName, bytes.NewReader(mail.CSV), gomail.WithFileContentType(csvContentType))
	if err != nil {
		return nil, err
	}
	return message, nil
}
