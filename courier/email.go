package courier

import (
	"context"
	"strconv"

	"github.com/artificial-polyglot/arti/utility/secret"

	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/utility/zip"
	"github.com/go-gomail/gomail"
)

func goMailSendMail(ctx context.Context, recipients []string, subject string, msg string,
	attachments []string) *log.Status {
	senderEmail := secret.Get(secret.SMTPSenderEmail)
	password := secret.Get(secret.SMTPPassword)
	smtpHost := secret.Get(secret.SMTPHostName)
	smtpPort, _ := strconv.Atoi(secret.Get(secret.SMTPHostPort))

	m := gomail.NewMessage()
	m.SetHeader("From", senderEmail)
	m.SetHeader("To", recipients...)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", msg)
	if len(attachments) > 0 { // the long-running warning has none
		zipFile, zipSize, err := zip.ZipFiles(attachments)
		if err != nil {
			_ = log.Error(ctx, 500, err, "Failed to create zip for attachment")
		} else if zipSize < 2000000 {
			m.Attach(zipFile)
		}
	}
	d := gomail.NewDialer(smtpHost, smtpPort, senderEmail, password)
	err := d.DialAndSend(m)
	if err != nil {
		return log.Error(ctx, 500, err, "Error sending email")
	}
	log.Info(ctx, "Email sent", smtpHost, smtpPort, subject, recipients)
	return nil
}
