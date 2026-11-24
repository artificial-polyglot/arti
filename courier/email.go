package courier

import (
	"context"
	"github.com/artificial-polyglot/arti/utility/secret"
	"os"
	"strconv"

	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/utility/zip"
	"github.com/go-gomail/gomail"
)

func GoMailSendMail(ctx context.Context, recipients []string, subject string, msg string,
	attachments []string) *log.Status {
	senderEmail := os.Getenv("SMTP_SENDER_EMAIL")
	password := secret.Get(secret.SMTPPassword)
	smtpHost := os.Getenv("SMTP_HOST_NAME")
	smtpPort, _ := strconv.Atoi(os.Getenv("SMTP_HOST_PORT"))

	m := gomail.NewMessage()
	m.SetHeader("From", senderEmail)
	m.SetHeader("To", recipients...)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", msg)
	zipFile, zipSize, err := zip.ZipFiles(attachments)
	if err != nil {
		_ = log.Error(ctx, 500, err, "Failed to create zip for attachment")
	} else if zipSize < 2000000 {
		m.Attach(zipFile)
	}
	d := gomail.NewDialer(smtpHost, smtpPort, senderEmail, password)
	err = d.DialAndSend(m)
	if err != nil {
		return log.Error(ctx, 500, err, "Error sending email")
	}
	log.Info(ctx, "Email sent", smtpHost, smtpPort, subject, recipients)
	return nil
}
