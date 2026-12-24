package courier

import (
	"context"
	"strconv"

	"github.com/artificial-polyglot/arti/utility/secret"

	log "github.com/artificial-polyglot/arti/logger"
	"github.com/go-gomail/gomail"
)

// goMailSendMail emails msg to the recipients.  Each recipient is sent a separate email, because an
// SMTP server that refuses one recipient of an email may send it to none of them, as Cloudflare
// does for an address that has not been verified.  It returns the last error.
func goMailSendMail(ctx context.Context, recipients []string, subject string, msg string) *log.Status {
	senderEmail := secret.Get(secret.SMTPSenderEmail)
	username := secret.Get(secret.SMTPUsername)
	if username == "" {
		username = senderEmail
	}
	password := secret.Get(secret.SMTPPassword)
	smtpHost := secret.Get(secret.SMTPHostName)
	smtpPort, _ := strconv.Atoi(secret.Get(secret.SMTPHostPort))

	d := gomail.NewDialer(smtpHost, smtpPort, username, password)
	var status *log.Status
	for _, recipient := range recipients {
		m := gomail.NewMessage()
		m.SetHeader("From", senderEmail)
		m.SetHeader("To", recipient)
		m.SetHeader("Subject", subject)
		m.SetBody("text/plain", msg)
		err := d.DialAndSend(m)
		if err != nil {
			status = log.Error(ctx, 500, err, "Error sending email to", recipient)
			continue
		}
		log.Info(ctx, "Email sent", smtpHost, smtpPort, subject, recipient)
	}
	return status
}
