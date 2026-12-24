package courier

import (
	"strings"
	"testing"
	"time"

	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
)

// Notification tells the notify_ok entries of req that the run succeeded, or, when status is an
// error, the notify_err entries that it failed: by email, ntfy or SQS. It returns an error only
// when an SQS message cannot be sent.
func (b *Courier) Notification(req request.Request, status *log.Status, duration time.Duration) *log.Status {
	//var st *log.Status
	if !testing.Testing() || IsCourierTest {
		var emailRecip []string
		var ntfyTopics []string
		var sqsURLS []string
		var subject string
		var message string
		var email string
		links := b.emailLinks()
		if status == nil {
			emailRecip, ntfyTopics, sqsURLS = b.groupRecipients(req.NotifyOk)
			subject = "SUCCESS: " + b.dataset
			message = b.successMsg(duration)
			email = message
			if links != "" {
				email = "SUCCESS: " + b.dataset + "\n\nDuration: " + duration.Round(100*time.Millisecond).String() +
					"\n\n" + links
			}
		} else {
			emailRecip, ntfyTopics, sqsURLS = b.groupRecipients(req.NotifyErr)
			subject = "FAILED: " + b.dataset
			message = b.failureMsg(status, duration)
			email = message
			if links != "" { // first, because the message ends with the whole request
				email = links + "\n\n" + message
			}
		}
		if len(emailRecip) > 0 {
			_ = goMailSendMail(b.ctx, emailRecip, subject, email)
		}
		if len(ntfyTopics) > 0 {
			for _, fy := range ntfyTopics {
				_ = sendNtfy(b.ctx, fy, status == nil, message, subject, "", "")
			}
		}
		if len(sqsURLS) > 0 {
			jsonMessage := b.jsonMsg(duration, status == nil)
			for _, queueURL := range sqsURLS {
				_, status = sqsEnqueue(b.ctx, queueURL, jsonMessage)
				if status != nil {
					return status
				}
			}
		}
	}
	return nil // Do not propagate error
}

func (b *Courier) failureMsg(status *log.Status, duration time.Duration) string {
	var message []string
	message = append(message, "FAILED: "+b.dataset)
	message = append(message, "Message: "+status.Message)
	if status.Err != "" {
		message = append(message, "Error: "+status.Err)
	}
	message = append(message, "Duration: "+duration.Round(100*time.Millisecond).String())
	message = append(message, "Stack Trace: "+status.Trace)
	message = append(message, "Request: "+status.Request)
	return strings.Join(message, "\n\n")
}

func (b *Courier) successMsg(duration time.Duration) string {
	var message []string
	message = append(message, "SUCCESS: "+b.dataset)
	message = append(message, "Duration: "+duration.Round(100*time.Millisecond).String())
	message = append(message, "Output: ")
	for _, file := range b.outputKeys {
		if strings.HasSuffix(file, ".html") {
			message = append(message, "\t"+b.bucket+", "+file+"\n")
		}
	}
	return strings.Join(message, "\n\n")
}

type completionMsg struct {
	DatasetName string `yaml:"dataset_name"`
	Success     bool   `yaml:"success"`
	Completion  string `yaml:"completion"`
	Duration    string `yaml:"duration"`
	Bucket      string `yaml:"bucket"`
	Object      string `yaml:"object"`
}

func (b *Courier) jsonMsg(duration time.Duration, success bool) completionMsg {
	var msg completionMsg
	msg.DatasetName = b.dataset
	msg.Success = success
	denver, err := time.LoadLocation("America/Denver")
	if err != nil {
		msg.Completion = time.Now().UTC().Format("2006-01-02T15:04:05Z")
	} else {
		msg.Completion = time.Now().In(denver).Format("2006-01-02T15:04:05Z")
	}
	msg.Duration = duration.Round(100 * time.Millisecond).String()
	msg.Bucket = b.bucket
	for _, file := range b.outputKeys {
		if strings.HasSuffix(file, "compare.json") {
			msg.Object = file
		}
	}
	return msg
}

func (b *Courier) groupRecipients(recipients []string) ([]string, []string, []string) {
	var email []string
	var ntfy []string
	var sqs []string
	for _, recip := range recipients {
		if strings.HasPrefix(recip, "sqs/") {
			sqs = append(sqs, recip)
		} else if strings.HasPrefix(recip, "ntfy/") {
			ntfy = append(ntfy, recip[5:])
		} else {
			email = append(email, recip)
		}
	}
	return email, ntfy, sqs
}

//sqs/vessel_AP
//https://sqs.us-west-2.amazonaws.com/078432969830/vessel_AP
